package ports

import (
	"net/http"
	"time"

	"telegrammost/internal/domain"
)

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}
type Repository interface {
	Dir() string
	ConfigurationDir() string
	ConfigurePortable(string) error
	Preferences() domain.Preferences
	SavePreferences(domain.Preferences) error
	SaveSettings(domain.Preferences) error
	SaveSession(domain.SavedSession) error
	LoadSession() (domain.SavedSession, error)
	ClearSession() error
	FavoritesFor(string, string, bool) ([]string, error)
	SetQuiet(string, time.Duration, time.Time) (domain.Preferences, error)
	NotificationPolicy(string, string, time.Time) (bool, bool)
	ChannelNotifications(string, string, *bool) ([]string, error)
	UIStateFor(string, *domain.UIState) (domain.UIState, error)
	ChatListFor(string, string, string, string) (domain.ChatListPreferences, error)
	SaveCustomAudio([]byte) error
	ReadCustomAudio() ([]byte, error)
}
type Desktop interface {
	SetUnread(bool)
	Run(bool)
	Command(uint32)
	IsForeground() bool
	Notify(string, string, bool)
	NotifyIncoming(string, string, bool, string, string, string, ...[]byte)
	PendingTarget(string, string) domain.NoticeTarget
	AcknowledgeNotice(uint64, string, string)
}

type LinkOpener interface {
	Enqueue(string) error
	Close()
}
