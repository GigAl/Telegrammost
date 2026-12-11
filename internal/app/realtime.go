package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type liveEvent struct {
	Type      string `json:"type"`
	ChannelID string `json:"channel_id,omitempty"`
	Data      any    `json:"data,omitempty"`
}

type eventHub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	status  []byte
}

func newEventHub() *eventHub { return &eventHub{clients: map[chan []byte]struct{}{}} }

func (h *eventHub) publish(event liveEvent) {
	if h == nil {
		return
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if event.Type == "transport" {
		h.status = data
	}
	for client := range h.clients {
		select {
		case client <- data:
		default:
			delete(h.clients, client)
			close(client)
		}
	}
}

func (h *eventHub) subscribe() (chan []byte, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan []byte, 128)
	h.clients[ch] = struct{}{}
	if h.status != nil {
		ch <- append([]byte(nil), h.status...)
	}
	ch <- []byte(`{"type":"resync"}`)
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.clients[ch]; ok {
			delete(h.clients, ch)
			close(ch)
		}
	}
}

func (h *eventHub) reset() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		close(c)
		delete(h.clients, c)
	}
	h.status = nil
}

func (a *app) events(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	a.mu.RLock()
	token := a.token
	a.mu.RUnlock()
	if token == "" {
		http.Error(w, "Сначала войдите в Mattermost", 401)
		return
	}
	if a.live == nil {
		http.Error(w, "Event transport unavailable", 503)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, unsubscribe := a.live.subscribe()
	defer unsubscribe()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case data, open := <-ch:
			if !open {
				return
			}
			a.mu.RLock()
			same := a.token == token
			a.mu.RUnlock()
			if !same {
				return
			}
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *app) authChanged() {
	a.requestUnreadRefresh()
	if a.authWake != nil {
		select {
		case a.authWake <- struct{}{}:
		default:
		}
	}
}

type liveCredentials struct{ base, token, user string }

func (a *app) credentials() liveCredentials {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return liveCredentials{a.base, a.token, a.userID}
}

func (a *app) currentCredentials(c liveCredentials) bool { return a.credentials() == c }

func (a *app) liveStatus(c liveCredentials, state string) {
	if state == "connected" {
		a.requestUnreadRefresh()
	}
	if a.currentCredentials(c) {
		a.live.publish(liveEvent{Type: "transport", Data: map[string]string{"state": state}})
	}
}

func (a *app) runRealtime(ctx context.Context) {
	defer a.live.reset()
	for {
		c := a.credentials()
		if c.token == "" || c.user == "" {
			a.liveStatus(c, "signed_out")
			select {
			case <-ctx.Done():
				return
			case <-a.authWake:
				continue
			}
		}
		worker, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); a.realtimeWorker(worker, c) }()
		select {
		case <-ctx.Done():
			cancel()
			<-done
			return
		case <-a.authWake:
			cancel()
			<-done
			a.live.reset()
		case <-done:
			cancel()
		}
	}
}

func websocketURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid Mattermost URL")
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("invalid Mattermost scheme")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/api/v4/websocket"
	u.RawPath = ""
	return u.String(), nil
}

type mmSocketEvent struct {
	Event     string                     `json:"event"`
	Data      map[string]json.RawMessage `json:"data"`
	Broadcast struct {
		Channel string `json:"channel_id"`
	} `json:"broadcast"`
}

func socketField(raw json.RawMessage) json.RawMessage {
	if len(raw) > 0 && raw[0] == '"' {
		var encoded string
		if json.Unmarshal(raw, &encoded) == nil {
			return json.RawMessage(encoded)
		}
	}
	return raw
}

func socketText(data map[string]json.RawMessage, key string) string {
	var s string
	_ = json.Unmarshal(data[key], &s)
	return s
}

type liveSeen struct {
	mu    sync.Mutex
	ids   map[string]bool
	order []string
}

func (s *liveSeen) add(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ids[id] {
		return false
	}
	s.ids[id] = true
	s.order = append(s.order, id)
	if len(s.order) > 10000 {
		delete(s.ids, s.order[0])
		s.order = s.order[1:]
	}
	return true
}

func (a *app) realtimeWorker(ctx context.Context, c liveCredentials) {
	endpoint, err := websocketURL(c.base)
	if err != nil {
		a.liveStatus(c, "offline")
		<-ctx.Done()
		return
	}
	seen := &liveSeen{ids: map[string]bool{}}
	retry := time.Second
	recoverSince := int64(0)
	connectedBefore := false
	for ctx.Err() == nil && a.currentCredentials(c) {
		a.liveStatus(c, "connecting")
		dialer := websocket.Dialer{Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 20 * time.Second, ReadBufferSize: 4096, WriteBufferSize: 4096}
		conn, res, err := dialer.DialContext(ctx, endpoint, http.Header{"Authorization": []string{"Bearer " + c.token}})
		if err != nil {
			if res != nil {
				res.Body.Close()
				if res.StatusCode == 401 {
					a.expireRealtime(c)
					return
				}
			}
		} else {
			serverOffset := int64(0)
			if res != nil {
				if date, e := http.ParseTime(res.Header.Get("Date")); e == nil {
					serverOffset = date.UnixMilli() - time.Now().UnixMilli()
				}
			}
			last, wasConnected := a.readRealtime(ctx, c, conn, seen, recoverSince, connectedBefore, serverOffset)
			if wasConnected {
				connectedBefore = true
				recoverSince = last
				retry = time.Second
			}
		}
		if ctx.Err() != nil || !a.currentCredentials(c) {
			return
		}
		a.liveStatus(c, "reconnecting")
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
		if retry < 30*time.Second {
			retry *= 2
			if retry > 30*time.Second {
				retry = 30 * time.Second
			}
		}
	}
}

func (a *app) readRealtime(ctx context.Context, c liveCredentials, conn *websocket.Conn, seen *liveSeen, recoverSince int64, recover bool, serverOffset int64) (int64, bool) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetReadLimit(8 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	var lastHealthy atomic.Int64
	lastHealthy.Store(time.Now().UnixMilli())
	conn.SetPongHandler(func(string) error {
		lastHealthy.Store(time.Now().UnixMilli())
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	connectionCtx, cancel := context.WithCancel(ctx)
	var work sync.WaitGroup
	defer func() { cancel(); conn.Close(); work.Wait() }()
	work.Add(1)
	go func() {
		defer work.Done()
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-connectionCtx.Done():
				return
			case <-ticker.C:
				if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)) != nil {
					conn.Close()
					return
				}
			}
		}
	}()
	connected := false
	for {
		var event mmSocketEvent
		if err := conn.ReadJSON(&event); err != nil {
			break
		}
		if !a.currentCredentials(c) || ctx.Err() != nil {
			break
		}
		lastHealthy.Store(time.Now().UnixMilli())
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if event.Event == "hello" {
			if connected {
				continue
			}
			connected = true
			a.liveStatus(c, "connected")
			a.live.publish(liveEvent{Type: "resync"})
			if recover && recoverSince > 0 {
				work.Add(1)
				go func() { defer work.Done(); a.recoverRealtime(connectionCtx, c, seen, recoverSince) }()
			}
			continue
		}
		if connected {
			a.dispatchRealtime(connectionCtx, c, event, seen)
		}
	}
	return lastHealthy.Load() + serverOffset - 1000, connected
}

func (a *app) expireRealtime(c liveCredentials) {
	a.mu.Lock()
	if a.base != c.base || a.token != c.token {
		a.mu.Unlock()
		return
	}
	a.base = ""
	a.token = ""
	a.userID = ""
	a.mu.Unlock()
	if a.store != nil {
		_ = a.store.ClearSession()
	}
	a.live.publish(liveEvent{Type: "auth_expired"})
	a.authChanged()
}

func (a *app) dispatchRealtime(ctx context.Context, c liveCredentials, event mmSocketEvent, seen *liveSeen) {
	if ctx.Err() != nil || !a.currentCredentials(c) {
		return
	}
	switch event.Event {
	case "emoji_added", "emoji_deleted":
		a.live.publish(liveEvent{Type: "emoji_changed"})
	case "posted", "post_deleted", "channel_viewed", "channel_member_updated", "channel_deleted", "user_added", "user_removed", "direct_added", "group_added":
		a.requestUnreadRefresh()
	}
	channel := event.Broadcast.Channel
	if channel == "" {
		channel = socketText(event.Data, "channel_id")
	}
	switch event.Event {
	case "preferences_changed", "preferences_deleted":
		a.live.publish(liveEvent{Type: "saved_messages_changed"})
	case "status_change":
		a.live.publish(liveEvent{Type: event.Event, Data: map[string]string{"user_id": socketText(event.Data, "user_id"), "status": socketText(event.Data, "status")}})
	case "posted", "post_edited", "post_deleted":
		raw := socketField(event.Data["post"])
		var p mmPost
		if json.Unmarshal(raw, &p) != nil || p.ID == "" {
			return
		}
		if p.ChannelID != "" {
			channel = p.ChannelID
		}
		if event.Event == "posted" && !seen.add(p.ID) {
			return
		}
		a.live.publish(liveEvent{Type: event.Event, ChannelID: channel, Data: map[string]any{"post": raw}})
		if event.Event == "posted" {
			a.notifyIncoming(c, p, event.Data)
		}
	case "reaction_added", "reaction_removed":
		raw := socketField(event.Data["reaction"])
		if !json.Valid(raw) {
			return
		}
		a.live.publish(liveEvent{Type: event.Event, ChannelID: channel, Data: map[string]any{"reaction": raw}})
	case "user_updated":
		var user struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			First    string `json:"first_name"`
			Last     string `json:"last_name"`
			Picture  int64  `json:"last_picture_update"`
		}
		if json.Unmarshal(socketField(event.Data["user"]), &user) != nil || user.ID == "" {
			return
		}
		a.live.publish(liveEvent{Type: event.Event, Data: map[string]any{"user": user}})
	case "channel_updated", "channel_created", "channel_deleted", "direct_added", "group_added", "user_added", "user_removed", "channel_member_updated", "channel_viewed", "post_pinned", "post_unpinned":
		data := map[string]any{}
		if raw := socketField(event.Data["channel"]); json.Valid(raw) {
			data["channel"] = raw
		}
		a.live.publish(liveEvent{Type: event.Event, ChannelID: channel, Data: data})
	}
}

func (a *app) recoverRealtime(ctx context.Context, c liveCredentials, seen *liveSeen, since int64) {
	var teams []struct {
		ID string `json:"id"`
	}
	if a.fetchMM(ctx, c.base, c.token, "users/me/teams", &teams) != nil {
		return
	}
	channels := map[string]mmChannel{}
	for _, t := range teams {
		var list []mmChannel
		if a.fetchMM(ctx, c.base, c.token, "users/me/teams/"+t.ID+"/channels", &list) != nil {
			continue
		}
		for _, ch := range list {
			if ch.Deleted == 0 && ch.LastPost > since {
				channels[ch.ID] = ch
			}
		}
	}
	for id := range channels {
		if ctx.Err() != nil || !a.currentCredentials(c) {
			return
		}
		var list struct {
			Posts map[string]json.RawMessage `json:"posts"`
		}
		if a.fetchMM(ctx, c.base, c.token, fmt.Sprintf("channels/%s/posts?since=%d", id, since), &list) != nil {
			continue
		}
		for _, raw := range list.Posts {
			var p mmPost
			if json.Unmarshal(raw, &p) != nil || p.Created <= since || p.Deleted != 0 {
				continue
			}
			a.dispatchRealtime(ctx, c, mmSocketEvent{Event: "posted", Data: map[string]json.RawMessage{"post": raw}}, seen)
		}
	}
	if a.currentCredentials(c) {
		a.live.publish(liveEvent{Type: "resync"})
	}
}
