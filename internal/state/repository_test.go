package state

import (
	"os"
	"path/filepath"
	"testing"

	"telegrammost/internal/domain"
)

func TestMalformedLegacySettingsDoNotPartiallyApply(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"sound":false,"font_size":"broken"}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(dir, nil)
	if s.Preferences() != domain.DefaultPreferences() {
		t.Fatalf("malformed settings changed defaults: %+v", s.Preferences())
	}
}
func TestChatListsReturnedByValue(t *testing.T) {
	s := New(t.TempDir(), nil)
	list, err := s.ChatListFor("account", "chat", "pin")
	if err != nil {
		t.Fatal(err)
	}
	list.Pinned[0] = "corrupted"
	again, err := s.ChatListFor("account", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Pinned[0] != "chat" {
		t.Fatal("caller mutated repository data")
	}
}
func TestSessionRequiresEncryption(t *testing.T) {
	s := New(t.TempDir(), nil)
	if err := s.SaveSession(domain.SavedSession{Token: "secret"}); err == nil {
		t.Fatal("saved session without encryption")
	}
	if _, err := os.Stat(filepath.Join(s.Dir(), "session.dpapi")); !os.IsNotExist(err) {
		t.Fatal("session file was created")
	}
}
