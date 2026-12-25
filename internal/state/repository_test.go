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
	list, err := s.ChatListFor("account", "chat", "pin", "")
	if err != nil {
		t.Fatal(err)
	}
	list.Pinned[0] = "corrupted"
	again, err := s.ChatListFor("account", "", "", "")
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

// Назначение папки переживает перезапуск и остаётся в пределах одной учётной записи.
func TestChatFolders_PersistenceAndIsolation(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	store := New(dir, nil)
	list, err := store.ChatListFor("account", "chat", "folder", "Работа")
	if err != nil {
		t.Fatal(err)
	}
	list.Folders["chat"] = "Изменено"

	// Act
	current, err := store.ChatListFor("account", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	reopened := New(dir, nil)
	saved, err := reopened.ChatListFor("account", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := reopened.ChatListFor("other", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	cleared, err := reopened.ChatListFor("account", "chat", "folder", "")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if current.Folders["chat"] != "Работа" || saved.Folders["chat"] != "Работа" ||
		len(other.Folders) != 0 || len(cleared.Folders) != 0 {
		t.Fatal("Нарушено сохранение или разделение папок")
	}
}

// Старая конфигурация сохраняет сворачивание в трей до явного выбора панели задач.
func TestPreferences_MinimizeToTaskbar(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	store := New(dir, nil)
	settings := store.Preferences()
	if settings.MinimizeToTaskbar {
		t.Fatal("По умолчанию окно должно сворачиваться в трей")
	}

	// Act
	settings.MinimizeToTaskbar = true
	if err := store.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}

	// Assert
	if !New(dir, nil).Preferences().MinimizeToTaskbar {
		t.Fatal("После перезапуска потерялся выбор панели задач")
	}
}
