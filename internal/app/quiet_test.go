package app

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQuietDurationsExpireAndPersist(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, kind := range []string{"sound", "notifications"} {
		for _, duration := range quietDurations {
			s := newStorage(t.TempDir())
			p, err := s.SetQuiet(kind, duration, now)
			if err != nil {
				t.Fatal(err)
			}
			s = newStorage(s.Dir())
			got := s.Preferences()
			if got != p {
				t.Fatal("pause lost on restart")
			}
			enabled, sound := s.NotificationPolicy("account", "room", now)
			if duration == 0 {
				if !enabled || !sound {
					t.Fatal("resume failed")
				}
				continue
			}
			if kind == "sound" {
				if !enabled || sound {
					t.Fatal("sound pause must preserve popups")
				}
			} else if enabled || sound {
				t.Fatal("notification pause must silence both")
			}
			if duration > 0 {
				enabled, sound = s.NotificationPolicy("account", "room", now.Add(duration))
				if !enabled || !sound {
					t.Fatal("pause did not expire at deadline", kind, duration)
				}
				if !muted(now.Add(duration).UnixMilli(), now.Add(duration-time.Millisecond)) {
					t.Fatal("pause expired too early")
				}
			} else {
				enabled, sound = s.NotificationPolicy("account", "room", now.Add(1000*time.Hour))
				if kind == "sound" && sound || kind == "notifications" && enabled {
					t.Fatal("permanent pause expired")
				}
			}
		}
	}
}
func TestChannelNotificationsAreScopedAndPersistent(t *testing.T) {
	s := newStorage(t.TempDir())
	disabled := false
	enabled := true
	if _, err := s.ChannelNotifications("server\nme", "room", &disabled); err != nil {
		t.Fatal(err)
	}
	s = newStorage(s.Dir())
	now := time.Now()
	for _, tc := range []struct {
		identity, channel string
		enabled           bool
	}{{"server\nme", "room", false}, {"server\nme", "dm", true}, {"server\nother", "room", true}, {"other-server\nme", "room", true}} {
		got, _ := s.NotificationPolicy(tc.identity, tc.channel, now)
		if got != tc.enabled {
			t.Fatal("channel preference leaked across scope", tc)
		}
	}
	s.SetQuiet("notifications", 10*time.Minute, now)
	got, _ := s.NotificationPolicy("server\nme", "room", now.Add(time.Hour))
	if got {
		t.Fatal("global expiry enabled muted channel")
	}
	if _, err := s.ChannelNotifications("server\nme", "room", &enabled); err != nil {
		t.Fatal(err)
	}
	s.SetQuiet("notifications", 0, now)
	got, _ = s.NotificationPolicy("server\nme", "room", now)
	if !got {
		t.Fatal("channel did not resume")
	}
}
func TestQuietSettingsAndQueuedNotifications(t *testing.T) {
	s := newStorage(t.TempDir())
	now := time.Now()
	s.SetQuiet("sound", time.Hour, now)
	p := s.Preferences()
	p.AutoLogin = false
	if err := s.SaveSettings(p); err != nil {
		t.Fatal(err)
	}
	if s.Preferences().SoundMutedUntil != now.Add(time.Hour).UnixMilli() {
		t.Fatal("settings erased pause")
	}
	d := &desktop{store: s}
	s.SetQuiet("notifications", 10*time.Minute, now)
	a := &app{store: s, desktop: d, base: "https://server", token: "token", userID: "me"}
	a.notifyIncoming(a.credentials(), mmPost{ID: "p", UserID: "other", ChannelID: "room", Message: "test"}, map[string]json.RawMessage{})
	if len(d.notices) != 0 {
		t.Fatal("muted incoming notification queued")
	}
	s.SetQuiet("notifications", 0, now)
	a.notifyIncoming(a.credentials(), mmPost{ID: "p", UserID: "other", ChannelID: "room", Message: "test"}, nil)
	if len(d.notices) != 1 || d.notices[0].sound {
		t.Fatal("sound pause did not apply to incoming message")
	}
}
func TestQuietAPIValidationAndChannelIsolation(t *testing.T) {
	s := newStorage(t.TempDir())
	a := &app{store: s, base: "https://server", token: "token", userID: "me"}
	for _, body := range []string{`{"kind":"sound","minutes":5}`, `{"kind":"other","minutes":10}`, `{"kind":"sound","minutes":4611686018427387904}`} {
		w := httptest.NewRecorder()
		a.quiet(w, httptest.NewRequest("POST", "/api/quiet", strings.NewReader(body)))
		if w.Code != 400 {
			t.Fatal("invalid pause accepted", w.Code)
		}
	}
	w := httptest.NewRecorder()
	a.channelNotifications(w, httptest.NewRequest("POST", "/api/channel-notifications", strings.NewReader(`{"channel_id":"room","enabled":false}`)))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	a.userID = "other"
	w = httptest.NewRecorder()
	a.channelNotifications(w, httptest.NewRequest("GET", "/api/channel-notifications", nil))
	if strings.Contains(w.Body.String(), "room") {
		t.Fatal("channel settings shared between accounts")
	}
	a.userID = ""
	w = httptest.NewRecorder()
	a.channelNotifications(w, httptest.NewRequest("GET", "/api/channel-notifications", nil))
	if w.Code != 401 {
		t.Fatal("unauthenticated read accepted")
	}
}
