package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeTimeout = 5 * time.Second
	// The server pings every 30 seconds, so a longer silence means it is gone.
	readTimeout = 75 * time.Second
)

type Chat struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
}

type FriendRequest struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	Direction string `json:"direction"`
}

func (r FriendRequest) Incoming() bool {
	return r.Direction == "incoming"
}

type Message struct {
	ID        int       `json:"id"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`
	Timestamp time.Time `json:"timestamp"`
}

// HistoryPage holds messages oldest first. NextCursor is 0 on the oldest page.
type HistoryPage struct {
	Messages   []Message `json:"messages"`
	NextCursor int       `json:"nextCursor"`
}

// Event is one server frame. Only the fields that match Type are set.
type Event struct {
	Type     string // joined, message, user_joined, user_left or error
	Message  Message
	Username string
	Code     string
	Error    string
}

type ChatSocket interface {
	Join(token string, chatID int) error
	Send(text string) error
	// Receive blocks until the next event and fails once the connection is gone.
	Receive() (Event, error)
	Close() error
}

type ChatClient interface {
	ListFriends(token string) ([]string, error)
	ListRequests(token string) ([]FriendRequest, error)
	SendRequest(token, username string) error
	AnswerRequest(token string, requestID int, accept bool) error
	OpenDirectChat(token, friend string) (Chat, error)
	// History returns the page before the given message id, or the newest page for 0.
	History(token string, chatID, before int) (HistoryPage, error)
	Connect() (ChatSocket, error)
}

type HTTPChatClient struct {
	api   apiClient
	wsURL string
}

func NewHTTPChatClient() *HTTPChatClient {
	baseURL := apiBaseURL()
	wsURL := strings.TrimSpace(os.Getenv("TUI_WS_BASE_URL"))
	if wsURL == "" {
		// http becomes ws and https becomes wss.
		wsURL = "ws" + strings.TrimPrefix(baseURL, "http")
	}
	return NewHTTPChatClientWith(baseURL, wsURL)
}

func NewHTTPChatClientWith(baseURL, wsURL string) *HTTPChatClient {
	return &HTTPChatClient{api: newAPIClient(baseURL), wsURL: wsURL}
}

func (c *HTTPChatClient) ListFriends(token string) ([]string, error) {
	var data struct {
		Friends []string `json:"friends"`
	}
	err := c.api.call(http.MethodGet, "/api/friend/list", token, nil, &data)
	return data.Friends, err
}

func (c *HTTPChatClient) ListRequests(token string) ([]FriendRequest, error) {
	var data struct {
		Requests []FriendRequest `json:"requests"`
	}
	err := c.api.call(http.MethodGet, "/api/friend/requests", token, nil, &data)
	return data.Requests, err
}

func (c *HTTPChatClient) SendRequest(token, username string) error {
	return c.api.call(http.MethodPost, "/api/friend/send", token, map[string]string{"username": username}, nil)
}

func (c *HTTPChatClient) AnswerRequest(token string, requestID int, accept bool) error {
	path := "/api/friend/reject"
	if accept {
		path = "/api/friend/accept"
	}
	return c.api.call(http.MethodPost, path, token, map[string]int{"requestId": requestID}, nil)
}

func (c *HTTPChatClient) OpenDirectChat(token, friend string) (Chat, error) {
	var data struct {
		Chat Chat `json:"chat"`
	}
	err := c.api.call(http.MethodPost, "/api/chat/direct", token, map[string]string{"username": friend}, &data)
	if err == nil && data.Chat.ID == 0 {
		err = fmt.Errorf("invalid server response: missing chat id")
	}
	return data.Chat, err
}

func (c *HTTPChatClient) History(token string, chatID, before int) (HistoryPage, error) {
	path := fmt.Sprintf("/api/chat/%d/messages", chatID)
	if before > 0 {
		path += "?" + url.Values{"before": {strconv.Itoa(before)}}.Encode()
	}
	var page HistoryPage
	err := c.api.call(http.MethodGet, path, token, nil, &page)
	return page, err
}

func (c *HTTPChatClient) Connect() (ChatSocket, error) {
	dialer := websocket.Dialer{HandshakeTimeout: writeTimeout, Proxy: http.ProxyFromEnvironment}
	conn, _, err := dialer.Dial(c.wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot reach the server: %w", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	reply := conn.PingHandler()
	conn.SetPingHandler(func(data string) error {
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		return reply(data)
	})
	return &websocketChatSocket{conn: conn}, nil
}

type websocketChatSocket struct {
	conn *websocket.Conn
}

func (s *websocketChatSocket) Join(token string, chatID int) error {
	return s.write("join", map[string]any{"token": token, "chatId": chatID})
}

func (s *websocketChatSocket) Send(text string) error {
	return s.write("chat", map[string]any{"text": text})
}

func (s *websocketChatSocket) write(kind string, payload map[string]any) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return s.conn.WriteJSON(map[string]any{"type": kind, "payload": payload})
}

func (s *websocketChatSocket) Receive() (Event, error) {
	var frame struct {
		Type    string          `json:"type"`
		Code    string          `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := s.conn.ReadJSON(&frame); err != nil {
		return Event{}, err
	}

	event := Event{Type: frame.Type, Code: frame.Code, Error: frame.Message}
	var err error
	switch frame.Type {
	case "message":
		err = json.Unmarshal(frame.Data, &event.Message)
	case "user_joined", "user_left":
		var data struct {
			Username string `json:"username"`
		}
		err = json.Unmarshal(frame.Data, &data)
		event.Username = data.Username
	}
	return event, err
}

func (s *websocketChatSocket) Close() error {
	return s.conn.Close()
}
