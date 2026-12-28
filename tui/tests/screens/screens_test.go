package screens_test

import (
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/db"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/models"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/screens"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type fakeAuth struct{}

func (fakeAuth) Login(_, password string) (services.Tokens, error) {
	if password != "password" {
		return services.Tokens{}, &services.APIError{Status: 401, Message: "Invalid username or password"}
	}
	return services.Tokens{AccessToken: "a", RefreshToken: "r"}, nil
}
func (f fakeAuth) Register(u, p string) (services.Tokens, error) { return f.Login(u, p) }
func (fakeAuth) Refresh(string) (services.Tokens, error) {
	return services.Tokens{}, &services.APIError{Status: 401}
}
func (fakeAuth) Logout(string) error { return nil }

// fakeChat is a tiny server with one chat. It is also the socket, and echoes.
type fakeChat struct {
	mu       sync.Mutex
	expired  bool
	friends  []string
	requests []services.FriendRequest
	events   chan services.Event
	closed   chan struct{}
	once     sync.Once
}

func (f *fakeChat) check() error {
	if f.expired {
		return &services.APIError{Status: 401}
	}
	return nil
}

func (f *fakeChat) ListFriends(string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.friends, f.check()
}

func (f *fakeChat) ListRequests(string) ([]services.FriendRequest, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests, f.check()
}

func (f *fakeChat) SendRequest(_, username string) error {
	if username == "nobody" {
		return &services.APIError{Status: 404, Message: "User not found"}
	}
	return nil
}

func (f *fakeChat) AnswerRequest(_ string, _ int, accept bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if accept {
		f.friends = append(f.friends, f.requests[0].Username)
	}
	f.requests = nil
	return nil
}

func (f *fakeChat) OpenDirectChat(string, string) (services.Chat, error) {
	return services.Chat{ID: 1}, nil
}

func (f *fakeChat) History(string, int, int) (services.HistoryPage, error) {
	return services.HistoryPage{Messages: []services.Message{
		{ID: 1, Username: "bob", Text: "from history\nbob: forged [red]tag"},
	}}, nil
}

func (f *fakeChat) Connect() (services.ChatSocket, error) { return f, nil }

func (f *fakeChat) Join(string, int) error {
	f.events <- services.Event{Type: "joined"}
	return nil
}

func (f *fakeChat) Send(text string) error {
	f.events <- services.Event{Type: "message", Message: services.Message{ID: 2, Username: "alice", Text: text}}
	return nil
}

func (f *fakeChat) Receive() (services.Event, error) {
	select {
	case event := <-f.events:
		return event, nil
	case <-f.closed:
		return services.Event{}, io.EOF
	}
}

func (f *fakeChat) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}

// terminal drives the real event loop on a simulated screen.
type terminal struct {
	t      *testing.T
	app    *tview.Application
	screen tcell.SimulationScreen
	chat   *fakeChat
}

func start(t *testing.T) *terminal {
	t.Helper()
	t.Setenv("TUI_DB_PATH", filepath.Join(t.TempDir(), "state.db"))
	db.InitDB()
	models.InitMigrations()

	chat := &fakeChat{events: make(chan services.Event, 8), closed: make(chan struct{})}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(100, 30)
	app := tview.NewApplication().SetScreen(screen)
	app.SetRoot(screens.NewUI(app, session.NewManager(fakeAuth{}), chat).Pages, true)

	done := make(chan error, 1)
	go func() { done <- app.Run() }()
	t.Cleanup(func() {
		app.Stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
		_ = db.CloseDB()
	})
	term := &terminal{t: t, app: app, screen: screen, chat: chat}
	term.see("Register")
	return term
}

func (term *terminal) text() string {
	var out strings.Builder
	term.app.QueueUpdate(func() {
		cells, width, _ := term.screen.GetContents()
		for i, cell := range cells {
			if i%width == 0 {
				out.WriteByte('\n')
			}
			out.WriteString(string(cell.Runes))
		}
	})
	return out.String()
}

func (term *terminal) see(want string) {
	term.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		text := term.text()
		if strings.Contains(text, want) {
			return
		}
		if time.Now().After(deadline) {
			term.t.Fatalf("screen never showed %q:%s", want, text)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (term *terminal) press(keys ...tcell.Key) {
	for _, key := range keys {
		term.app.QueueEvent(tcell.NewEventKey(key, 0, tcell.ModNone))
	}
}

func (term *terminal) write(text string) {
	for _, r := range text {
		term.app.QueueEvent(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

func (term *terminal) submitLogin(password string) {
	term.t.Helper()
	term.write("l")
	term.see("TUI-Chat login")
	term.write("alice")
	term.press(tcell.KeyTab)
	term.write(password)
	term.press(tcell.KeyTab, tcell.KeyEnter)
}

func (term *terminal) login() {
	term.t.Helper()
	term.submitLogin("password")
	term.see("Logged in as alice")
}

func TestLoginShowsTheServerErrorAndKeepsTheForm(t *testing.T) {
	term := start(t)
	term.submitLogin("wrong")
	term.see("Invalid username or password")
	term.see("TUI-Chat login")
	term.see("alice")
}

func TestRegisterRequiresMatchingPasswords(t *testing.T) {
	term := start(t)
	term.write("r")
	term.see("TUI-Chat register")
	term.write("alice")
	term.press(tcell.KeyTab)
	term.write("password")
	term.press(tcell.KeyTab)
	term.write("different")
	term.press(tcell.KeyTab, tcell.KeyEnter)
	term.see("must match")
}

func TestAcceptARequestThenChat(t *testing.T) {
	term := start(t)
	term.chat.mu.Lock()
	term.chat.requests = []services.FriendRequest{{ID: 5, Username: "bob", Direction: "incoming"}}
	term.chat.mu.Unlock()
	term.login()

	term.write("r")
	term.see("Accept bob")
	term.press(tcell.KeyEnter)
	term.see("No pending requests")
	term.write("q")
	term.see("Logged in as alice")
	term.write("c")
	term.see("Open chat")
	term.press(tcell.KeyEnter)
	term.see("Chat with bob")
	term.see("Connected")

	// History stays on one line and shows style tags as plain text.
	term.see("bob: from history bob: forged [red]tag")
	term.write("hello bob")
	term.press(tcell.KeyEnter)
	term.see("alice: hello bob")

	term.chat.events <- services.Event{Type: "message", Message: services.Message{ID: 3, Username: "bob", Text: "hi alice"}}
	term.see("bob: hi alice") // Appears with no key pressed.
	term.chat.events <- services.Event{Type: "error", Code: "RATE_LIMITED", Error: "slow down"}
	term.see("Not sent: slow down")

	term.press(tcell.KeyEscape)
	term.see("Open chat")
	select {
	case <-term.chat.closed:
	case <-time.After(time.Second):
		t.Fatal("leaving did not close the socket")
	}
}

func TestAddFriendReportsBothOutcomes(t *testing.T) {
	term := start(t)
	term.login()
	term.write("a")
	term.see("Send request")
	term.write("nobody")
	term.press(tcell.KeyTab, tcell.KeyEnter)
	term.see("User not found")

	term.press(tcell.KeyBacktab, tcell.KeyCtrlU)
	term.write("bob")
	term.press(tcell.KeyTab, tcell.KeyEnter)
	term.see("Request sent to bob.")
}

func TestExpiredSessionAsksForLoginInsteadOfShowingNoContacts(t *testing.T) {
	term := start(t)
	term.login()
	term.chat.mu.Lock()
	term.chat.expired = true
	term.chat.mu.Unlock()
	term.write("c")
	term.see("Session expired")
	term.press(tcell.KeyEnter)
	term.see("TUI-Chat login")
}
