// Package session keeps the logged-in user and renews expired access tokens.
package session

import (
	"errors"
	"sync"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/db"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/models"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
)

var ErrLoggedOut = errors.New("you are logged out, log in again")

// Manager remembers its own user, so two terminals sharing one state file can
// be logged in as different people.
type Manager struct {
	auth services.AuthClient

	mu       sync.Mutex
	username string
}

func NewManager(auth services.AuthClient) *Manager {
	return &Manager{auth: auth}
}

// Resume restores the most recent session saved on this machine, if any.
func (m *Manager) Resume() {
	m.mu.Lock()
	defer m.mu.Unlock()

	dbu, err := db.GetDB()
	if err != nil {
		return
	}
	var user models.User
	result := dbu.Where("jwt <> ''").Order("updated_at DESC").Limit(1).Find(&user)
	if result.Error == nil && result.RowsAffected == 1 {
		m.username = user.Username
	}
}

// Username is empty when nobody is logged in.
func (m *Manager) Username() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.username
}

func (m *Manager) Login(username, password string) error {
	return m.start(username, password, m.auth.Login)
}

func (m *Manager) Register(username, password string) error {
	return m.start(username, password, m.auth.Register)
}

func (m *Manager) start(username, password string, authenticate func(string, string) (services.Tokens, error)) error {
	tokens, err := authenticate(username, password)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if err := save(username, tokens); err != nil {
		return err
	}
	m.username = username
	return nil
}

// Logout always clears the local session. The error only says that the server
// could not be told to revoke the refresh token.
func (m *Manager) Logout() error {
	err := m.Do(m.auth.Logout)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.username != "" {
		_ = save(m.username, services.Tokens{})
		m.username = ""
	}
	return err
}

// Do runs call with the access token. If the server refuses the token, it is
// renewed once and the call is repeated.
func (m *Manager) Do(call func(token string) error) error {
	token, err := m.token()
	if err != nil {
		return err
	}
	if err = call(token); !services.IsUnauthorized(err) {
		return err
	}
	if token, err = m.renew(token); err != nil {
		return err
	}
	return call(token)
}

func (m *Manager) token() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	user, err := load(m.username)
	return user.Jwt, err
}

func (m *Manager) renew(rejected string) (string, error) {
	// Refresh tokens are single-use, so only one caller may spend the current one.
	m.mu.Lock()
	defer m.mu.Unlock()

	user, err := load(m.username)
	if err != nil {
		return "", err
	}
	if user.Jwt != rejected {
		return user.Jwt, nil // Another caller renewed it first.
	}

	tokens, err := m.auth.Refresh(user.JwtRefresh)
	if services.IsUnauthorized(err) {
		_ = save(m.username, services.Tokens{})
		m.username = ""
		return "", ErrLoggedOut
	}
	if err != nil {
		return "", err
	}
	return tokens.AccessToken, save(m.username, tokens)
}

func load(username string) (models.User, error) {
	if username == "" {
		return models.User{}, ErrLoggedOut
	}
	dbu, err := db.GetDB()
	if err != nil {
		return models.User{}, err
	}
	var user models.User
	if err := dbu.Where("username = ?", username).Limit(1).Find(&user).Error; err != nil {
		return models.User{}, err
	}
	if user.Jwt == "" {
		return models.User{}, ErrLoggedOut
	}
	return user, nil
}

func save(username string, tokens services.Tokens) error {
	dbu, err := db.GetDB()
	if err != nil {
		return err
	}
	var user models.User
	if err := dbu.Where("username = ?", username).Limit(1).Find(&user).Error; err != nil {
		return err
	}
	user.Username = username
	user.Jwt = tokens.AccessToken
	user.JwtRefresh = tokens.RefreshToken
	return dbu.Save(&user).Error
}
