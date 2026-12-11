package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWebSocketEventsAndNotificationsWithoutPolling(t *testing.T) {
	var restCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sub/api/v4/users/anna" {
			w.Write([]byte(`{"first_name":"Анна","last_name":"Иванова","username":"anna.system"}`))
			return
		}
		if r.URL.Path == "/sub/api/v4/users/anna/image" {
			w.Write([]byte("avatar"))
			return
		}
		if r.URL.Path != "/sub/api/v4/websocket" {
			restCalls.Add(1)
			w.WriteHeader(500)
			return
		}
		if r.Header.Get("Authorization") != "Bearer private-token" {
			w.WriteHeader(401)
			return
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteJSON(map[string]any{"event": "hello", "data": map[string]string{"server_version": "test"}})
		for _, p := range []mmPost{{ID: "incoming", ChannelID: "room", UserID: "anna", Message: "Привет!", Created: 1}, {ID: "own", ChannelID: "room", UserID: "me", Created: 2}, {ID: "system", ChannelID: "room", UserID: "anna", Type: "system_join_channel", Created: 3}} {
			encoded, _ := json.Marshal(p)
			_ = conn.WriteJSON(map[string]any{"event": "posted", "data": map[string]string{"post": string(encoded), "sender_name": "Анна", "channel_display_name": "Общий"}})
		}
		_ = conn.WriteJSON(map[string]any{"event": "reaction_added", "data": map[string]string{"reaction": `{"user_id":"anna","post_id":"incoming","emoji_name":"+1"}`}, "broadcast": map[string]string{"channel_id": "room"}})
		_ = conn.WriteJSON(map[string]any{"event": "user_updated", "data": map[string]any{"user": map[string]any{"id": "anna", "last_picture_update": 123, "token": "must-not-forward"}}})
		for {
			if _, _, err = conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	d := &desktop{}
	a := &app{base: server.URL + "/sub", token: "private-token", userID: "me", client: server.Client(), store: newStorage(t.TempDir()), desktop: d, live: newEventHub(), authWake: make(chan struct{}, 1)}
	ch, unsub := a.live.subscribe()
	// The selected chat remains remembered while the native frame is hidden.
	a.activeChannel = "room"
	defer unsub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); a.runRealtime(ctx) }()
	defer func() { cancel(); <-done }()
	got := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for !got["posted"] || !got["reaction_added"] || !got["user_updated"] {
		select {
		case data := <-ch:
			if strings.Contains(string(data), "private-token") || strings.Contains(string(data), "must-not-forward") {
				t.Fatal("token leaked to UI")
			}
			var event liveEvent
			_ = json.Unmarshal(data, &event)
			got[event.Type] = true
		case <-deadline:
			t.Fatal("WebSocket events not delivered", got)
		}
	}
	// The event is published immediately before the native notification is queued.
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		d.mu.Lock()
		n := len(d.notices)
		d.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	d.mu.Lock()
	if len(d.notices) != 1 || d.notices[0].body != "Анна Иванова: Привет!" || string(d.notices[0].avatar) != "avatar" || !d.notices[0].sound || d.notices[0].postID != "incoming" {
		t.Errorf("unexpected notifications: %+v", d.notices)
	}
	d.mu.Unlock()
	if restCalls.Load() != 0 {
		t.Fatal("live messages triggered REST polling")
	}
}

func TestWebSocketReconnectRecoversMissedMessages(t *testing.T) {
	var connections atomic.Int32
	stamp := time.Now().UnixMilli()
	var recovered atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v4/websocket":
			n := connections.Add(1)
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.WriteJSON(map[string]any{"event": "hello"})
			if n == 1 {
				return
			}
			_ = conn.WriteJSON(map[string]any{"event": "posted", "data": map[string]string{"post": fmt.Sprintf(`{"id":"live","channel_id":"room","user_id":"anna","message":"Live","create_at":%d}`, stamp+20)}})
			for {
				if _, _, err = conn.ReadMessage(); err != nil {
					return
				}
			}
		case "/api/v4/users/me/teams":
			writeJSON(w, []map[string]string{{"id": "team"}})
		case "/api/v4/users/me/teams/team/channels":
			writeJSON(w, []mmChannel{{ID: "room", LastPost: stamp + 20}})
		case "/api/v4/channels/room/posts":
			recovered.Store(true)
			writeJSON(w, map[string]any{"posts": map[string]mmPost{"missed": {ID: "missed", ChannelID: "room", UserID: "anna", Message: "Missed", Created: stamp + 10}, "live": {ID: "live", ChannelID: "room", UserID: "anna", Message: "Live", Created: stamp + 20}}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "token", userID: "me", client: server.Client(), live: newEventHub(), authWake: make(chan struct{}, 1)}
	ch, unsub := a.live.subscribe()
	defer unsub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); a.runRealtime(ctx) }()
	defer func() { cancel(); <-done }()
	counts := map[string]int{}
	end := time.After(5 * time.Second)
	for counts["missed"] == 0 || counts["live"] == 0 {
		select {
		case data := <-ch:
			var e struct {
				Type string `json:"type"`
				Data struct {
					Post mmPost `json:"post"`
				} `json:"data"`
			}
			_ = json.Unmarshal(data, &e)
			if e.Type == "posted" {
				counts[e.Data.Post.ID]++
			}
		case <-end:
			t.Fatal("recovery failed", counts)
		}
	}
	if !recovered.Load() || connections.Load() < 2 {
		t.Fatal("connection did not reconnect and recover")
	}
	if counts["live"] != 1 {
		t.Fatal("live/recovered message delivered twice")
	}
}

func TestEventsStreamRequiresAuthAndStopsOnAccountChange(t *testing.T) {
	a := &app{base: "https://example.com", token: "secret-token", userID: "me", secret: "key", live: newEventHub()}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/events", a.events)
	server := httptest.NewUnstartedServer(a.guard(mux))
	a.host = server.Listener.Addr().String()
	server.Start()
	defer server.Close()
	res, err := server.Client().Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("anonymous event stream accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
	req.Header.Set("X-App-Key", "key")
	res, err = server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil || !strings.Contains(line, "resync") || strings.Contains(line, "secret-token") {
		t.Fatal("invalid bootstrap event", line, err)
	}
	a.mu.Lock()
	a.token = "different"
	a.mu.Unlock()
	a.live.publish(liveEvent{Type: "posted", Data: map[string]string{"message": "different account"}})
	data := make([]byte, 1024)
	for {
		n, err := res.Body.Read(data)
		if strings.Contains(string(data[:n]), "different account") {
			t.Fatal("new account leaked into old stream")
		}
		if err != nil {
			break
		}
	}
}

func TestAvatarBytesPassThroughAuthenticatedProxy(t *testing.T) {
	image := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 1, 2}
	u := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/users/alice/image" || r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(image)
	}))
	defer u.Close()
	a := &app{base: u.URL, token: "secret", client: u.Client()}
	w := httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("GET", "/api/mm/users/alice/image?_=123", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || string(w.Body.Bytes()) != string(image) {
		t.Fatal("avatar proxy corrupted image", w.Code)
	}
}
