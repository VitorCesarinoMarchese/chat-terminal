package services

import (
	"errors"
	"net/http"
)

type Tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

type AuthClient interface {
	Login(username, password string) (Tokens, error)
	Register(username, password string) (Tokens, error)
	// Refresh spends the refresh token: the server accepts each one only once.
	Refresh(refreshToken string) (Tokens, error)
	Logout(accessToken string) error
}

type HTTPAuthClient struct {
	api apiClient
}

func NewHTTPAuthClient() *HTTPAuthClient {
	return NewHTTPAuthClientWith(apiBaseURL())
}

func NewHTTPAuthClientWith(baseURL string) *HTTPAuthClient {
	return &HTTPAuthClient{api: newAPIClient(baseURL)}
}

func (c *HTTPAuthClient) Login(username, password string) (Tokens, error) {
	return c.tokens("/api/auth/login", map[string]string{"username": username, "password": password})
}

func (c *HTTPAuthClient) Register(username, password string) (Tokens, error) {
	return c.tokens("/api/auth/register", map[string]string{"username": username, "password": password})
}

func (c *HTTPAuthClient) Refresh(refreshToken string) (Tokens, error) {
	return c.tokens("/api/auth/refresh", map[string]string{"refreshToken": refreshToken})
}

func (c *HTTPAuthClient) Logout(accessToken string) error {
	return c.api.call(http.MethodPost, "/api/auth/logout", accessToken, nil, nil)
}

func (c *HTTPAuthClient) tokens(path string, body any) (Tokens, error) {
	var tokens Tokens
	if err := c.api.call(http.MethodPost, path, "", body, &tokens); err != nil {
		return Tokens{}, err
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		return Tokens{}, errors.New("invalid server response: missing tokens")
	}
	return tokens, nil
}
