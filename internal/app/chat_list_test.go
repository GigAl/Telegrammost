package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestChatListPortablePersistenceAndIsolation(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	config := filepath.Join(dir, "telegrammost.json")
	if err := s.ConfigurePortable(config); err != nil {
		t.Fatal(err)
	}
	identity := "https://server\nme"
	s.ChatListFor(identity, "room1", "pin", "")
	s.ChatListFor(identity, "room2", "pin", "")
	s.ChatListFor(identity, "room1", "pin", "")
	state, err := s.ChatListFor(identity, "dm", "hide", "")
	if err != nil || len(state.Pinned) != 2 || len(state.Hidden) != 1 {
		t.Fatal(state, err)
	}
	p := s.Preferences()
	p.FontSize = 17
	s.SaveSettings(p)
	selected := uiState{Filter: "direct", View: "favorites"}
	s.UIStateFor(identity, &selected)
	s = newStorage(dir)
	if err = s.ConfigurePortable(config); err != nil {
		t.Fatal(err)
	}
	state, err = s.ChatListFor(identity, "", "", "")
	if err != nil || len(state.Pinned) != 2 || len(state.Hidden) != 1 {
		t.Fatal("pins/hidden lost during settings/UI writes", state, err)
	}
	other, _ := s.ChatListFor("https://other\nme", "", "", "")
	if len(other.Pinned) != 0 || len(other.Hidden) != 0 {
		t.Fatal("cross-server data leaked")
	}
	other, _ = s.ChatListFor("https://server\nother", "", "", "")
	if len(other.Pinned) != 0 {
		t.Fatal("cross-user pins leaked")
	}
	state, _ = s.ChatListFor(identity, "dm", "show", "")
	if len(state.Hidden) != 0 {
		t.Fatal("unhide failed")
	}
	state, _ = s.ChatListFor(identity, "room1", "hide", "")
	if len(state.Pinned) != 1 {
		t.Fatal("hidden chat remained pinned")
	}
}
func TestLeaveChatOnlyRemovesOwnMembership(t *testing.T) {
	kind, name, status := "O", "general", 200
	deletes := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing auth")
		}
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(mmChannel{ID: "room", Type: kind, Name: name})
			return
		}
		if r.Method != "DELETE" || r.URL.Path != "/api/v4/channels/room/members/me" {
			t.Error("unsafe membership operation", r.Method, r.URL.Path)
		}
		deletes++
		w.WriteHeader(status)
		w.Write([]byte(`{"message":"not allowed"}`))
	}))
	defer upstream.Close()
	a := &app{base: upstream.URL, token: "token", userID: "me", client: upstream.Client(), store: newStorage(t.TempDir())}
	callLeave := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.leaveChat(w, httptest.NewRequest("POST", "/api/chat-leave", strings.NewReader(`{"channel_id":"room","user_id":"other"}`)))
		return w
	}
	if w := callLeave(); w.Code != 200 || deletes != 1 {
		t.Fatal("leave failed", w.Code, w.Body.String())
	}
	kind = "D"
	if w := callLeave(); w.Code != 400 || deletes != 1 {
		t.Fatal("DM membership deleted")
	}
	kind = "O"
	name = "town-square"
	status = 403
	if w := callLeave(); w.Code != 403 || deletes != 2 {
		t.Fatal("server default-channel policy ignored")
	}
	name = "general"
	status = 403
	if w := callLeave(); w.Code != 403 {
		t.Fatal("server denial hidden", w.Code)
	}
	if allowedMattermostRequest("DELETE", "channels/room/members/other") {
		t.Fatal("broad proxy membership deletion allowed")
	}
	a.userID = ""
	if w := callLeave(); w.Code != 401 {
		t.Fatal("unauthenticated leave allowed")
	}
}
