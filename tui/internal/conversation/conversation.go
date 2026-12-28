// Package conversation keeps one chat in sync with the server. It knows nothing
// about the UI, so the reconnect logic can be tested on its own.
package conversation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
)

const (
	defaultMinBackoff = 500 * time.Millisecond
	defaultMaxBackoff = 10 * time.Second
)

var ErrNotConnected = errors.New("not connected, message not sent")

type Client interface {
	History(token string, chatID, before int) (services.HistoryPage, error)
	Connect() (services.ChatSocket, error)
}

type Session interface {
	Do(call func(token string) error) error
}

// Conversation calls OnMessages with every known message in order, and OnStatus
// with a short text about the connection. Both run on the goroutine of Run.
type Conversation struct {
	ChatID     int
	Client     Client
	Session    Session
	OnMessages func([]services.Message)
	OnStatus   func(string)
	MinBackoff time.Duration
	MaxBackoff time.Duration

	mu     sync.Mutex
	socket services.ChatSocket // Set only while joined.

	// Used only by the goroutine of Run.
	messages []services.Message
}

// Send does not show the message. It appears once the server has saved it and
// broadcast it back, so the screen never shows something that was lost.
func (c *Conversation) Send(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.socket == nil {
		return ErrNotConnected
	}
	if err := c.socket.Send(text); err != nil {
		return ErrNotConnected
	}
	return nil
}

// Run stays connected until ctx is cancelled or the session ends.
func (c *Conversation) Run(ctx context.Context) {
	minBackoff, maxBackoff := c.MinBackoff, c.MaxBackoff
	if minBackoff <= 0 {
		minBackoff = defaultMinBackoff
	}
	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}

	c.OnStatus("Connecting...")
	backoff := minBackoff
	for {
		synced, err := c.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, session.ErrLoggedOut) {
			c.OnStatus("Session expired, log in again")
			return
		}
		if synced {
			backoff = minBackoff
		}

		c.OnStatus(fmt.Sprintf("Disconnected, retrying in %s...", backoff))
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// runOnce handles a single connection and reports whether it got in sync.
func (c *Conversation) runOnce(ctx context.Context) (synced bool, err error) {
	socket, err := c.Client.Connect()
	if err != nil {
		return false, err
	}
	// Receive cannot be interrupted, so cancelling closes the socket under it.
	stop := context.AfterFunc(ctx, func() { _ = socket.Close() })
	defer stop()
	defer func() {
		c.setSocket(nil)
		_ = socket.Close()
	}()

	// Join before loading history. Messages sent in between then arrive twice,
	// which merge removes. The other order would lose them.
	if err := c.join(socket); err != nil {
		return false, err
	}
	if err := c.loadHistory(); err != nil {
		return false, err
	}
	c.setSocket(socket)
	c.OnStatus("Connected")

	for {
		event, err := socket.Receive()
		if err != nil {
			return true, err
		}
		switch event.Type {
		case "message":
			c.merge([]services.Message{event.Message})
		case "user_joined":
			c.OnStatus(event.Username + " is here")
		case "user_left":
			c.OnStatus(event.Username + " left")
		case "error":
			c.OnStatus("Not sent: " + event.Error)
		}
	}
}

func (c *Conversation) join(socket services.ChatSocket) error {
	// The server closes the socket after refusing a token. Reporting that as a
	// 401 makes Do renew the token; the repeated join then fails on the closed
	// socket and the next attempt uses the new token.
	return c.Session.Do(func(token string) error {
		if err := socket.Join(token, c.ChatID); err != nil {
			return err
		}
		for {
			event, err := socket.Receive()
			if err != nil {
				return err
			}
			switch {
			case event.Type == "joined":
				return nil
			case event.Type == "error" && event.Code == "UNAUTHORIZED":
				return &services.APIError{Status: 401, Message: event.Error}
			case event.Type == "error":
				return errors.New(event.Error)
			}
		}
	})
}

// loadHistory fetches the newest page. After a reconnect it keeps going back
// until it reaches a message already on screen, so a long outage leaves no gap.
func (c *Conversation) loadHistory() error {
	newestKnown := 0
	if len(c.messages) > 0 {
		newestKnown = c.messages[len(c.messages)-1].ID
	}

	var missed []services.Message
	before := 0
	for {
		var page services.HistoryPage
		err := c.Session.Do(func(token string) (err error) {
			page, err = c.Client.History(token, c.ChatID, before)
			return err
		})
		if err != nil {
			return err
		}
		missed = append(missed, page.Messages...)
		if newestKnown == 0 || page.NextCursor == 0 || page.NextCursor <= newestKnown {
			break
		}
		before = page.NextCursor
	}
	// Merged only when complete: a half-loaded gap would look like it was closed.
	c.merge(missed)
	return nil
}

// merge adds unseen messages and keeps the list sorted by id.
func (c *Conversation) merge(incoming []services.Message) {
	known := make(map[int]struct{}, len(c.messages))
	for _, message := range c.messages {
		known[message.ID] = struct{}{}
	}
	added := false
	for _, message := range incoming {
		if _, ok := known[message.ID]; ok {
			continue
		}
		known[message.ID] = struct{}{}
		c.messages = append(c.messages, message)
		added = true
	}
	if !added {
		return
	}
	sort.Slice(c.messages, func(i, j int) bool { return c.messages[i].ID < c.messages[j].ID })
	c.OnMessages(append([]services.Message(nil), c.messages...))
}

func (c *Conversation) setSocket(socket services.ChatSocket) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.socket = socket
}
