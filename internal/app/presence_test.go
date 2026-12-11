package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

type fakePresence struct {
	idle   time.Duration
	locked bool
	err    error
}

func (s *fakePresence) Presence() (time.Duration, bool, error) { return s.idle, s.locked, s.err }
func (s *fakePresence) PresenceChanges() <-chan struct{}       { return nil }

func TestPresenceTransitionsAndHeartbeat(t *testing.T) {
	var statuses []string
	failNext := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" || r.URL.Path != "/sub/api/v4/users/user/status" || r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["user_id"] != "user" {
			t.Errorf("bad payload: %v %v", body, err)
		}
		statuses = append(statuses, body["status"])
		if failNext {
			failNext = false
			w.WriteHeader(503)
			return
		}
		writeJSON(w, body)
	}))
	defer server.Close()
	a := &app{base: server.URL + "/sub", token: "token", userID: "user", client: server.Client()}
	source := &fakePresence{}
	state := &presenceSync{}
	now := time.Now()
	sync := func(after time.Duration) {
		t.Helper()
		if err := a.syncPresence(context.Background(), source, state, now.Add(after)); err != nil {
			t.Fatal(err)
		}
	}
	sync(0)
	sync(5 * time.Second) // No network traffic for unchanged state.
	sync(time.Minute)     // Keep online alive on the server.
	source.idle = 5*time.Minute - time.Millisecond
	sync(65 * time.Second)
	source.idle = 5 * time.Minute
	sync(70 * time.Second)
	sync(10 * time.Minute) // Away needs no heartbeat.
	source.idle = 0
	sync(11 * time.Minute)
	source.locked = true
	sync(11*time.Minute + time.Second) // Lock wins even after recent input.
	source.locked = false
	sync(11*time.Minute + 2*time.Second)
	source.err = errors.New("Windows unavailable")
	if a.syncPresence(context.Background(), source, state, now.Add(12*time.Minute)) == nil {
		t.Fatal("expected sample error")
	}
	source.err = nil
	source.locked = true
	failNext = true
	if a.syncPresence(context.Background(), source, state, now.Add(12*time.Minute)) == nil {
		t.Fatal("expected HTTP error")
	}
	sync(12*time.Minute + 5*time.Second) // Retry failed transition.
	a.token = ""
	sync(13 * time.Minute) // Signed out: no requests.
	a.token = "token"
	sync(14 * time.Minute) // Re-login resends even the same state.
	want := []string{"online", "online", "away", "online", "away", "online", "away", "away", "away"}
	if !reflect.DeepEqual(statuses, want) {
		t.Fatalf("statuses %v, want %v", statuses, want)
	}
}

func TestPresenceCanceledAndChangedSession(t *testing.T) {
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count++; writeJSON(w, map[string]string{}) }))
	defer server.Close()
	a := &app{base: server.URL, token: "token", userID: "user", client: server.Client()}
	s := &fakePresence{}
	state := &presenceSync{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.syncPresence(ctx, s, state, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("request after cancellation")
	}
	state.status = "online"
	state.confirmedAt = time.Now()
	a.token = "new-token"
	if err := a.syncPresence(context.Background(), s, state, time.Now()); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("new session did not synchronize")
	}
}
