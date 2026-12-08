package app

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableSettingsAndSelectionsSurviveChanges(t *testing.T) {
	profile, folder := t.TempDir(), t.TempDir()
	s := newStorage(profile)
	p := s.Preferences()
	p.FontSize = 18
	p.Theme = "dark"
	if err := s.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	want := uiState{TeamID: "team", ChannelID: "room", Filter: "direct", View: "favorites"}
	s.UIStateFor("server\nuser", &want)
	config := filepath.Join(folder, "telegrammost.json")
	if err := s.ConfigurePortable(config); err != nil {
		t.Fatal(err)
	}
	p.DayBackground = "day.png"
	p.NightBackground = "night.png"
	if err := s.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	want.ChannelID = "room2"
	if _, err := s.UIStateFor("server\nuser", &want); err != nil {
		t.Fatal(err)
	}
	s = newStorage(profile)
	if err := s.ConfigurePortable(config); err != nil {
		t.Fatal(err)
	}
	if s.Preferences() != p {
		t.Fatal("portable appearance lost", s.Preferences())
	}
	got, err := s.UIStateFor("server\nuser", nil)
	if err != nil || got != want {
		t.Fatal("selection lost", got, err)
	}
	data, _ := os.ReadFile(config)
	var doc struct {
		Accounts map[string]uiState `json:"accounts"`
	}
	if json.Unmarshal(data, &doc) != nil || doc.Accounts["server\nuser"] != want {
		t.Fatal("invalid portable document")
	}
}

func TestConfiguredBackgroundUsesOnlyConfiguredRaster(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	if err := s.ConfigurePortable(filepath.Join(dir, "telegrammost.json")); err != nil {
		t.Fatal(err)
	}
	img, err := assets.ReadFile("web/logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "day.png"), img, 0600); err != nil {
		t.Fatal(err)
	}
	p := s.Preferences()
	p.DayBackground = "day.png"
	p.NightBackground = "telegrammost.json"
	s.SaveSettings(p)
	a := &app{store: s}
	w := httptest.NewRecorder()
	a.background(w, httptest.NewRequest("GET", "/api/background?theme=light&path=telegrammost.json", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || len(w.Body.Bytes()) != len(img) {
		t.Fatal("day background failed", w.Code)
	}
	w = httptest.NewRecorder()
	a.background(w, httptest.NewRequest("GET", "/api/background?theme=dark", nil))
	if w.Code != 400 {
		t.Fatal("non-image config served as background")
	}
}
