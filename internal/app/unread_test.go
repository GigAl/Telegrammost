package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTrayUnreadCountsAllTeamsAndExcludesMutedChats(t *testing.T) {
	for _, tc := range []struct {
		name           string
		total1, total2 int
		mute, deleted  bool
		want           bool
	}{
		{"all read", 3, 3, false, false, false},
		{"blue unread", 4, 3, false, false, true},
		{"gray unread only", 4, 3, true, false, false},
		{"another team unread", 3, 4, false, false, true},
		{"muted plus another team", 4, 4, true, false, true},
		{"deleted unread", 4, 3, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer token" {
					t.Error("missing account authorization")
				}
				var value any
				switch {
				case r.URL.Path == "/api/v4/users/me/teams":
					value = []map[string]string{{"id": "team1"}, {"id": "team2"}}
				case strings.HasSuffix(r.URL.Path, "/members"):
					id := "room1"
					if strings.Contains(r.URL.Path, "team2") {
						id = "room2"
					}
					value = []map[string]any{{"channel_id": id, "msg_count": 3}}
				default:
					id, total, deleted := "room1", tc.total1, 0
					if tc.deleted {
						deleted = 1
					}
					if strings.Contains(r.URL.Path, "team2") {
						id, total, deleted = "room2", tc.total2, 0
					}
					value = []map[string]any{{"id": id, "total_msg_count": total, "delete_at": deleted}}
				}
				json.NewEncoder(w).Encode(value)
			}))
			defer server.Close()
			s := newStorage(t.TempDir())
			if tc.mute {
				enabled := false
				if _, err := s.ChannelNotifications(server.URL+"\nme", "room1", &enabled); err != nil {
					t.Fatal(err)
				}
			}
			a := &app{base: server.URL, token: "token", userID: "me", client: server.Client(), store: s}
			got, err := a.hasUnreadMessages(context.Background(), a.credentials())
			if err != nil || got != tc.want {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestUnreadRefreshQueueCoalesces(t *testing.T) {
	a := &app{unreadWake: make(chan struct{}, 1)}
	for i := 0; i < 1000; i++ {
		a.requestUnreadRefresh()
	}
	if len(a.unreadWake) != 1 {
		t.Fatal("unread event queue is not bounded")
	}
}

func TestUnreadMonitorWorksWithoutWebViewAndClearsAfterReadAndLogout(t *testing.T) {
	var read, calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var data any
		switch {
		case strings.HasSuffix(r.URL.Path, "/teams"):
			data = []map[string]string{{"id": "team1"}}
		case strings.HasSuffix(r.URL.Path, "/members"):
			data = []map[string]any{{"channel_id": "room1", "msg_count": read.Load()}}
		default:
			data = []map[string]any{{"id": "room1", "total_msg_count": 1}}
		}
		json.NewEncoder(w).Encode(data)
	}))
	defer server.Close()
	d := &desktop{}
	a := &app{base: server.URL, token: "token", userID: "me", client: server.Client(), desktop: d, live: newEventHub(), unreadWake: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.runUnreadMonitor(ctx) }()
	defer func() { cancel(); <-done }()
	wait := func(want bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			d.mu.Lock()
			got := d.unread
			d.mu.Unlock()
			if got == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("tray unread did not become %v", want)
	}
	wait(true)
	before := calls.Load()
	time.Sleep(450 * time.Millisecond)
	if calls.Load() != before {
		t.Fatal("unread monitor polled without an event")
	}
	read.Store(1)
	a.dispatchRealtime(ctx, a.credentials(), mmSocketEvent{Event: "channel_viewed"}, nil)
	wait(false)
	read.Store(0)
	a.requestUnreadRefresh()
	wait(true)
	a.mu.Lock()
	a.token = ""
	a.userID = ""
	a.mu.Unlock()
	a.authChanged()
	wait(false)
}
