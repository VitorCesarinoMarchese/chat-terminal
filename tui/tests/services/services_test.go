package services_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/gorilla/websocket"
)

// serve answers every request with one reply and records what was sent.
func serve(t *testing.T, status int, reply string) (url string, sent *string) {
	t.Helper()
	sent = new(string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*sent = strings.Join([]string{r.Method, r.URL.String(), r.Header.Get("Authorization"), string(body)}, "|")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(server.Close)
	return server.URL, sent
}

func TestRefreshSendsTheTokenAndDecodesTheNewPair(t *testing.T) {
	url, sent := serve(t, 200, `{"success":true,"data":{"accessToken":"a","refreshToken":"r"}}`)
	tokens, err := services.NewHTTPAuthClientWith(url).Refresh("old")
	if err != nil || tokens != (services.Tokens{AccessToken: "a", RefreshToken: "r"}) {
		t.Fatalf("Refresh() = %+v, %v", tokens, err)
	}
	if *sent != `POST|/api/auth/refresh||{"refreshToken":"old"}` {
		t.Fatalf("sent %q", *sent)
	}
}

func TestHistoryUsesTheCursorAndTreatsNullAsTheEnd(t *testing.T) {
	url, sent := serve(t, 200, `{"success":true,"data":{"messages":[{"id":7,"username":"bob","text":"hi","timestamp":"2026-01-02T03:04:05Z"}],"nextCursor":null}}`)
	page, err := services.NewHTTPChatClientWith(url, "").History("tok", 3, 9)
	if err != nil || page.NextCursor != 0 || len(page.Messages) != 1 || page.Messages[0].Username != "bob" {
		t.Fatalf("History() = %+v, %v", page, err)
	}
	if *sent != "GET|/api/chat/3/messages?before=9|Bearer tok|" {
		t.Fatalf("sent %q", *sent)
	}
}

func TestErrorsKeepTheServerMessageAndStatus(t *testing.T) {
	url, _ := serve(t, 401, `{"success":false,"error":"Invalid or expired token"}`)
	_, err := services.NewHTTPChatClientWith(url, "").ListFriends("tok")
	if !services.IsUnauthorized(err) || err.Error() != "Invalid or expired token" {
		t.Fatalf("err = %v", err)
	}
}

func TestInvalidRepliesAreErrors(t *testing.T) {
	for name, reply := range map[string]string{
		"not json":         "<html>",
		"failure with 200": `{"success":false}`,
		"missing chat":     `{"success":true,"data":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := serve(t, 200, reply)
			if _, err := services.NewHTTPChatClientWith(url, "").OpenDirectChat("tok", "bob"); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	url, _ := serve(t, 502, "<html>")
	if _, err := services.NewHTTPAuthClientWith(url).Login("a", "b"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v", err)
	}
}

func TestSocketSpeaksTheProtocol(t *testing.T) {
	received := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for range 2 {
			var frame json.RawMessage
			if conn.ReadJSON(&frame) != nil {
				return
			}
			received <- string(frame)
		}
		for _, frame := range []string{
			`{"type":"joined","data":{"chatId":4}}`,
			`{"type":"message","data":{"id":1,"chatId":4,"username":"bob","text":"hi","timestamp":"2026-01-02T03:04:05Z"}}`,
			`{"type":"user_left","data":{"username":"bob","chatId":4}}`,
			`{"type":"error","code":"RATE_LIMITED","message":"slow down"}`,
		} {
			_ = conn.WriteMessage(websocket.TextMessage, []byte(frame))
		}
	}))
	defer server.Close()

	socket, err := services.NewHTTPChatClientWith(server.URL, "ws"+strings.TrimPrefix(server.URL, "http")).Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	if err := socket.Join("tok", 4); err != nil {
		t.Fatal(err)
	}
	if err := socket.Send("hello"); err != nil {
		t.Fatal(err)
	}
	if got := <-received; got != `{"payload":{"chatId":4,"token":"tok"},"type":"join"}` {
		t.Fatalf("join frame = %s", got)
	}
	if got := <-received; got != `{"payload":{"text":"hello"},"type":"chat"}` {
		t.Fatalf("chat frame = %s", got)
	}

	var events []services.Event
	for range 4 {
		event, err := socket.Receive()
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if events[0].Type != "joined" || events[1].Message.Text != "hi" || events[2].Username != "bob" || events[3].Code != "RATE_LIMITED" {
		t.Fatalf("events = %+v", events)
	}
	if _, err := socket.Receive(); err == nil {
		t.Fatal("expected an error after the server closed")
	}
}
