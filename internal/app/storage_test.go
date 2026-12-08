package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionProtectedAndRestored(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	want := savedSession{Server: "https://mattermost.example.com", Token: "unique-test-secret-token", UserID: "user123"}
	if err := s.SaveSession(want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "session.dpapi"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(want.Token)) || bytes.Contains(data, []byte(want.Server)) {
		t.Fatal("session was stored unencrypted")
	}
	got, err := newStorage(dir).LoadSession()
	if err != nil || got != want {
		t.Fatalf("restore: %+v %v", got, err)
	}
	data[len(data)/2] ^= 0x40
	if err = os.WriteFile(filepath.Join(dir, "session.dpapi"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.LoadSession(); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if err = s.ClearSession(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "session.dpapi")); !os.IsNotExist(err) {
		t.Fatal("saved session not removed")
	}
}
func TestAutoLoginReturnsUserWithoutToken(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			w.WriteHeader(401)
			return
		}
		writeJSON(w, map[string]string{"id": "alice", "username": "alice"})
	}))
	defer upstream.Close()
	a := &app{base: upstream.URL, token: "test-secret", client: upstream.Client(), store: newStorage(t.TempDir())}
	w := httptest.NewRecorder()
	a.session(w, httptest.NewRequest("GET", "/api/session", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "test-secret") {
		t.Fatal("session exposes credentials")
	}
	var data struct {
		Authenticated bool              `json:"authenticated"`
		User          map[string]string `json:"user"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || !data.Authenticated || data.User["id"] != "alice" {
		t.Fatal("auto login failed", w.Body.String())
	}
}
func TestInvalidSavedLoginClearsSession(t *testing.T) {
	u := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer u.Close()
	s := newStorage(t.TempDir())
	if err := s.SaveSession(savedSession{Server: u.URL, Token: "bad", UserID: "alice"}); err != nil {
		t.Fatal(err)
	}
	a := &app{base: u.URL, token: "bad", userID: "alice", client: u.Client(), store: s}
	w := httptest.NewRecorder()
	a.session(w, httptest.NewRequest("GET", "/api/session", nil))
	if a.token != "" || !strings.Contains(w.Body.String(), "false") {
		t.Fatal("expired session retained")
	}
	if _, err := s.LoadSession(); !os.IsNotExist(err) {
		t.Fatal("expired session remains on disk")
	}
}
