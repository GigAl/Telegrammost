package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppearanceMigrationAndRestart(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"notifications":false,"sound":true,"auto_login":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := newStorage(dir)
	p := s.Preferences()
	if p.ChatRowHeight != 56 || p.FontSize != 14 || p.Notifications || !p.Sound {
		t.Fatal("old preferences migration", p)
	}
	p.ChatRowHeight, p.FontSize, p.Theme = 68, 18, "dark"
	if err := s.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	if got := newStorage(dir).Preferences(); got != p {
		t.Fatal("appearance lost on restart", got)
	}
	a := &app{store: s}
	for _, body := range []string{`{"font_size":99}`, `{"chat_row_height":0}`, `{"theme":"bad"}`} {
		w := httptest.NewRecorder()
		a.settings(w, httptest.NewRequest("POST", "/api/settings", strings.NewReader(body)))
		if w.Code != 400 || s.Preferences() != p {
			t.Fatal("invalid preference accepted", body, w.Code)
		}
	}
}

func TestUIStateRestartAndAccountIsolation(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	want := uiState{TeamID: "team1", ChannelID: "channel1", Filter: "direct", View: "favorites"}
	if _, err := s.UIStateFor("https://one\nuser1", &want); err != nil {
		t.Fatal(err)
	}
	s = newStorage(dir)
	got, err := s.UIStateFor("https://one\nuser1", nil)
	if err != nil || got != want {
		t.Fatal("selection lost on restart", got, err)
	}
	for _, identity := range []string{"https://two\nuser1", "https://one\nuser2"} {
		got, err = s.UIStateFor(identity, nil)
		if err != nil || got.ChannelID != "" || got.Filter != "all" || got.View != "all" {
			t.Fatal("selection leaked across accounts", got, err)
		}
	}
	a := &app{store: s, base: "https://one", userID: "user1"}
	for _, body := range []string{`{"filter":"all","view":"bad"}`, `{"filter":"direct","view":"all","channel_id":"../secret"}`} {
		w := httptest.NewRecorder()
		a.uiState(w, httptest.NewRequest("POST", "/api/ui-state", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal("invalid selection accepted")
		}
	}
	a.userID = ""
	w := httptest.NewRecorder()
	a.uiState(w, httptest.NewRequest("GET", "/api/ui-state", nil))
	if w.Code != 401 {
		t.Fatal("unauthenticated UI state access")
	}
}
