package conversation_test

import (
	"context"
	"errors"
	"io"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/conversation"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
)

type fakeSocket struct {
	events chan services.Event
	closed chan struct{}
	once   sync.Once
}

func (s *fakeSocket) Join(string, int) error {
	s.events <- services.Event{Type: "joined"}
	return nil
}
func (s *fakeSocket) Send(string) error { return nil }
func (s *fakeSocket) Close() error {
	s.once.Do(func() { close(s.closed) })
	return nil
}
func (s *fakeSocket) Receive() (services.Event, error) {
	select {
	case event := <-s.events:
		return event, nil
	case <-s.closed:
		return services.Event{}, io.EOF
	}
}

// fakeServer pages through ids 1..last, two per page.
type fakeServer struct {
	mu        sync.Mutex
	last      int
	refuse    int // Connections to refuse before accepting one.
	pages     int
	onHistory func(*fakeSocket)
	sockets   chan *fakeSocket
	current   *fakeSocket
}

func (f *fakeServer) Connect() (services.ChatSocket, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refuse > 0 {
		f.refuse--
		return nil, errors.New("refused")
	}
	f.current = &fakeSocket{events: make(chan services.Event, 16), closed: make(chan struct{})}
	f.sockets <- f.current
	return f.current, nil
}

func (f *fakeServer) History(_ string, _, before int) (services.HistoryPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pages++
	if f.onHistory != nil {
		f.onHistory(f.current)
	}
	end := f.last
	if before > 0 {
		end = before - 1
	}
	page := services.HistoryPage{}
	for id := max(end-1, 1); id <= end; id++ {
		page.Messages = append(page.Messages, message(id))
	}
	if end > 2 {
		page.NextCursor = end - 1
	}
	return page, nil
}

func message(id int) services.Message { return services.Message{ID: id, Text: "m"} }

type sessionFunc func(func(string) error) error

func (f sessionFunc) Do(call func(string) error) error { return f(call) }

var loggedIn = sessionFunc(func(call func(string) error) error { return call("token") })

type harness struct {
	chat *conversation.Conversation
	ids  chan []int
	stop func()
	done chan struct{}
}

func run(t *testing.T, server *fakeServer, auth conversation.Session) *harness {
	t.Helper()
	server.sockets = make(chan *fakeSocket, 8)
	h := &harness{ids: make(chan []int, 32), done: make(chan struct{})}
	h.chat = &conversation.Conversation{
		ChatID: 1, Client: server, Session: auth,
		MinBackoff: time.Millisecond, MaxBackoff: 4 * time.Millisecond,
		OnStatus: func(string) {},
		OnMessages: func(all []services.Message) {
			ids := make([]int, len(all))
			for i, m := range all {
				ids[i] = m.ID
			}
			h.ids <- ids
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.stop = cancel
	go func() { h.chat.Run(ctx); close(h.done) }()
	t.Cleanup(func() { cancel(); h.finished(t) })
	return h
}

func (h *harness) finished(t *testing.T) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

func (h *harness) expect(t *testing.T, want ...int) {
	t.Helper()
	select {
	case got := <-h.ids:
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("messages = %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %v", want)
	}
}

func TestMessageArrivingDuringHistoryLoadIsShownOnce(t *testing.T) {
	server := &fakeServer{last: 2}
	server.onHistory = func(socket *fakeSocket) {
		socket.events <- services.Event{Type: "message", Message: message(2)} // Also in the page.
		socket.events <- services.Event{Type: "message", Message: message(3)}
	}
	h := run(t, server, loggedIn)
	h.expect(t, 1, 2)
	h.expect(t, 1, 2, 3)
}

func TestLateMessageIsSortedIntoPlace(t *testing.T) {
	server := &fakeServer{last: 1}
	h := run(t, server, loggedIn)
	h.expect(t, 1)
	socket := <-server.sockets
	socket.events <- services.Event{Type: "message", Message: message(4)}
	h.expect(t, 1, 4)
	socket.events <- services.Event{Type: "message", Message: message(3)}
	h.expect(t, 1, 3, 4)
}

func TestReconnectFillsAGapLongerThanOnePage(t *testing.T) {
	server := &fakeServer{last: 3}
	h := run(t, server, loggedIn)
	h.expect(t, 2, 3) // First open loads the newest page only.

	server.mu.Lock()
	server.last, server.refuse, server.pages = 9, 3, 0
	server.mu.Unlock()
	_ = (<-server.sockets).Close()

	h.expect(t, 2, 3, 4, 5, 6, 7, 8, 9)
	server.mu.Lock()
	defer server.mu.Unlock()
	if server.pages != 4 { // 8-9, 6-7, 4-5 and 2-3, never back to the start.
		t.Fatalf("loaded %d pages, want 4", server.pages)
	}
}

func TestSendFailsWhileDisconnected(t *testing.T) {
	h := run(t, &fakeServer{refuse: 1 << 30}, loggedIn)
	if err := h.chat.Send("hi"); !errors.Is(err, conversation.ErrNotConnected) {
		t.Fatalf("Send() = %v", err)
	}
}

func TestRunStopsWhenCancelledOrLoggedOut(t *testing.T) {
	h := run(t, &fakeServer{last: 1}, loggedIn)
	h.expect(t, 1)
	h.stop()
	h.finished(t)

	run(t, &fakeServer{last: 1}, sessionFunc(func(func(string) error) error {
		return session.ErrLoggedOut
	})).finished(t)
}
