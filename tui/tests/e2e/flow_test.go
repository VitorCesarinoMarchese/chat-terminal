// Package e2e_test runs two real clients against a real backend and database.
package e2e_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/conversation"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/db"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/models"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
)

// network is a TCP proxy in front of the backend that can be unplugged.
type network struct {
	listener net.Listener
	target   string
	mu       sync.Mutex
	down     bool
	conns    []net.Conn
}

func newNetwork(t *testing.T, target string) *network {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	n := &network{listener: listener, target: target}
	t.Cleanup(func() { n.set(true); _ = listener.Close() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go n.forward(client)
		}
	}()
	return n
}

func (n *network) forward(client net.Conn) {
	n.mu.Lock()
	if n.down {
		n.mu.Unlock()
		_ = client.Close()
		return
	}
	backend, err := net.Dial("tcp", n.target)
	if err != nil {
		n.mu.Unlock()
		_ = client.Close()
		return
	}
	n.conns = append(n.conns, client, backend)
	n.mu.Unlock()
	go func() { _, _ = io.Copy(backend, client); _ = backend.Close() }()
	_, _ = io.Copy(client, backend)
	_ = client.Close()
}

func (n *network) set(down bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.down = down
	if down {
		for _, conn := range n.conns {
			_ = conn.Close()
		}
		n.conns = nil
	}
}

type person struct {
	t       *testing.T
	name    string
	session *session.Manager
	client  *services.HTTPChatClient
	chat    *conversation.Conversation

	mu     sync.Mutex
	texts  []string
	status string
}

func newPerson(t *testing.T, name, host string) *person {
	t.Helper()
	base := "http://" + host
	p := &person{
		t: t, name: name,
		session: session.NewManager(services.NewHTTPAuthClientWith(base)),
		client:  services.NewHTTPChatClientWith(base, "ws://"+host),
	}
	if err := p.session.Register(name, "password123"); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p *person) do(call func(token string) error) {
	p.t.Helper()
	if err := p.session.Do(call); err != nil {
		p.t.Fatalf("%s: %v", p.name, err)
	}
}

// open enters the chat with a friend and returns a function that leaves it.
func (p *person) open(friend string) (leave func()) {
	p.t.Helper()
	var chat services.Chat
	p.do(func(token string) (err error) { chat, err = p.client.OpenDirectChat(token, friend); return err })

	p.mu.Lock()
	p.texts, p.status = nil, ""
	p.mu.Unlock()
	p.chat = &conversation.Conversation{
		ChatID: chat.ID, Client: p.client, Session: p.session,
		MinBackoff: 20 * time.Millisecond, MaxBackoff: 100 * time.Millisecond,
		OnMessages: func(all []services.Message) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.texts = p.texts[:0]
			for _, message := range all {
				p.texts = append(p.texts, message.Username+":"+message.Text)
			}
		},
		OnStatus: func(status string) { p.mu.Lock(); defer p.mu.Unlock(); p.status = status },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.chat.Run(ctx); close(done) }()
	stop := sync.OnceFunc(func() { cancel(); <-done })
	p.t.Cleanup(stop)
	return stop
}

// say retries while the connection is still being set up.
func (p *person) say(text string) {
	p.t.Helper()
	p.eventually("send "+text, func() bool { return p.chat.Send(text) == nil })
}

func (p *person) sees(want ...string) {
	p.t.Helper()
	p.eventually(fmt.Sprintf("messages %v", want), func() bool {
		return strings.Join(p.texts, "|") == strings.Join(want, "|")
	})
}

func (p *person) eventually(what string, check func() bool) {
	p.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		p.mu.Lock()
		ok := check()
		texts, status := fmt.Sprint(p.texts), p.status
		p.mu.Unlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("%s: timed out waiting for %s; has %s, status %q", p.name, what, texts, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRegisterBefriendChatReopenAndRecover(t *testing.T) {
	base := os.Getenv("TUI_E2E_API_URL")
	if base == "" {
		t.Skip("set TUI_E2E_API_URL to a running backend")
	}
	target, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TUI_DB_PATH", filepath.Join(t.TempDir(), "state.db"))
	db.InitDB()
	models.InitMigrations()
	t.Cleanup(func() { _ = db.CloseDB() })

	suffix := fmt.Sprint(time.Now().UnixNano())
	aliceNetwork := newNetwork(t, target.Host)
	alice := newPerson(t, "alice"+suffix, aliceNetwork.listener.Addr().String())
	bob := newPerson(t, "bob"+suffix, target.Host)

	// Friendship.
	alice.do(func(token string) error { return alice.client.SendRequest(token, bob.name) })
	bob.do(func(token string) error {
		requests, err := bob.client.ListRequests(token)
		if err != nil {
			return err
		}
		if len(requests) != 1 || !requests[0].Incoming() || requests[0].Username != alice.name {
			return fmt.Errorf("unexpected requests %+v", requests)
		}
		return bob.client.AnswerRequest(token, requests[0].ID, true)
	})

	// Live chat.
	a, b := alice.name+":", bob.name+":"
	leaveAlice := alice.open(bob.name)
	bob.open(alice.name)
	alice.say("hi")
	bob.sees(a + "hi")
	bob.say("hello")
	alice.sees(a+"hi", b+"hello")

	// Leave, miss a message, come back to the full history.
	leaveAlice()
	bob.say("while you were out")
	bob.sees(a+"hi", b+"hello", b+"while you were out")
	alice.open(bob.name)
	alice.sees(a+"hi", b+"hello", b+"while you were out")

	// Lose the network mid-chat, then recover without a gap or a duplicate.
	aliceNetwork.set(true)
	alice.eventually("disconnect", func() bool { return strings.HasPrefix(alice.status, "Disconnected") })
	if err := alice.chat.Send("lost"); err == nil {
		t.Fatal("Send() succeeded while offline")
	}
	bob.say("are you there?")
	bob.sees(a+"hi", b+"hello", b+"while you were out", b+"are you there?")
	aliceNetwork.set(false)
	alice.say("back")
	want := []string{a + "hi", b + "hello", b + "while you were out", b + "are you there?", a + "back"}
	alice.sees(want...)
	bob.sees(want...)
}
