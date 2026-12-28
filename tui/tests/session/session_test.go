package session_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/db"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/models"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
)

var unauthorized = &services.APIError{Status: 401, Message: "expired"}

// fakeAuth accepts each refresh token once, like the server.
type fakeAuth struct {
	mu        sync.Mutex
	issued    int
	valid     services.Tokens
	refreshes int
	loggedOut bool
}

func (f *fakeAuth) issue() services.Tokens {
	f.issued++
	f.valid = services.Tokens{AccessToken: fmt.Sprintf("access-%d", f.issued), RefreshToken: fmt.Sprintf("refresh-%d", f.issued)}
	return f.valid
}

func (f *fakeAuth) Login(string, string) (services.Tokens, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.issue(), nil
}

func (f *fakeAuth) Register(username, password string) (services.Tokens, error) {
	return f.Login(username, password)
}

func (f *fakeAuth) Refresh(token string) (services.Tokens, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshes++
	if token != f.valid.RefreshToken {
		return services.Tokens{}, unauthorized
	}
	return f.issue(), nil
}

func (f *fakeAuth) Logout(string) error {
	f.loggedOut = true
	return nil
}

func (f *fakeAuth) call(token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token != f.valid.AccessToken {
		return unauthorized
	}
	return nil
}

func (f *fakeAuth) expireAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.valid.AccessToken = "changed"
}

func setup(t *testing.T) (*fakeAuth, *session.Manager) {
	t.Helper()
	t.Setenv("TUI_DB_PATH", filepath.Join(t.TempDir(), "state.db"))
	db.InitDB()
	models.InitMigrations()
	t.Cleanup(func() { _ = db.CloseDB() })
	auth := &fakeAuth{}
	return auth, session.NewManager(auth)
}

func login(t *testing.T, manager *session.Manager, username string) {
	t.Helper()
	if err := manager.Login(username, "password"); err != nil {
		t.Fatal(err)
	}
}

func TestDoRenewsAnExpiredTokenOnceForManyCallers(t *testing.T) {
	auth, manager := setup(t)
	login(t, manager, "alice")
	auth.expireAccess()

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := manager.Do(auth.call); err != nil {
				t.Errorf("Do() = %v", err)
			}
		}()
	}
	wg.Wait()
	if auth.refreshes != 1 {
		t.Fatalf("refreshed %d times, want 1", auth.refreshes)
	}
}

func TestDoEndsTheSessionWhenTheRefreshTokenIsRefused(t *testing.T) {
	auth, manager := setup(t)
	login(t, manager, "alice")
	auth.valid = services.Tokens{AccessToken: "other", RefreshToken: "other"}

	if err := manager.Do(auth.call); !errors.Is(err, session.ErrLoggedOut) {
		t.Fatalf("Do() = %v, want ErrLoggedOut", err)
	}
	if manager.Username() != "" {
		t.Fatal("still logged in")
	}
}

func TestDoDoesNotRenewForOtherErrors(t *testing.T) {
	auth, manager := setup(t)
	login(t, manager, "alice")
	want := errors.New("offline")
	if err := manager.Do(func(string) error { return want }); !errors.Is(err, want) {
		t.Fatalf("Do() = %v", err)
	}
	if auth.refreshes != 0 {
		t.Fatal("must not refresh")
	}
}

func TestResumeRestoresTheLastSessionButNotAfterLogout(t *testing.T) {
	auth, manager := setup(t)
	login(t, manager, "alice")

	restarted := session.NewManager(auth)
	restarted.Resume()
	if restarted.Username() != "alice" {
		t.Fatalf("Username() = %q", restarted.Username())
	}
	if err := restarted.Do(auth.call); err != nil {
		t.Fatal(err)
	}

	if err := restarted.Logout(); err != nil || !auth.loggedOut {
		t.Fatalf("Logout() = %v, server told: %v", err, auth.loggedOut)
	}
	again := session.NewManager(auth)
	again.Resume()
	if again.Username() != "" {
		t.Fatalf("resumed %q after logout", again.Username())
	}
}

func TestTwoTerminalsSharingAStateFileKeepTheirOwnUser(t *testing.T) {
	aliceAuth, alice := setup(t)
	login(t, alice, "alice")
	bob := session.NewManager(&fakeAuth{issued: 100})
	login(t, bob, "bob")

	if err := alice.Do(aliceAuth.call); err != nil {
		t.Fatalf("alice got another user's token: %v", err)
	}
}
