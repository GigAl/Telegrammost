package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"telegrammost/internal/domain"
)

type Repository struct {
	protector     domain.SecretProtector
	mu            sync.Mutex
	dir           string
	configPath    string
	uiSelections  map[string]uiState
	chatLists     map[string]chatListPreferences
	prefs         preferences
	channelAlerts map[string]map[string]bool
}

func New(dir string, protector domain.SecretProtector) *Repository {
	s := &Repository{dir: dir, protector: protector, prefs: domain.DefaultPreferences(), channelAlerts: map[string]map[string]bool{}}
	if data, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		candidate := s.prefs
		if json.Unmarshal(data, &candidate) == nil {
			s.prefs = candidate
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "channel-notifications.json")); err == nil {
		_ = json.Unmarshal(data, &s.channelAlerts)
		if s.channelAlerts == nil {
			s.channelAlerts = map[string]map[string]bool{}
		}
	}
	s.prefs = domain.NormalizeLegacyPreferences(s.prefs)
	s.loadChatLists()
	return s
}

func (s *Repository) Preferences() preferences { s.mu.Lock(); defer s.mu.Unlock(); return s.prefs }

func (s *Repository) write(name string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.dir, name))
}

func (s *Repository) SavePreferences(p preferences) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.SoundMutedUntil = s.prefs.SoundMutedUntil
	p.NotificationsMutedUntil = s.prefs.NotificationsMutedUntil
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err = s.writePreferences(data); err != nil {
		return err
	}
	s.prefs = p
	return nil
}

func (s *Repository) SaveSettings(p preferences) error {
	if err := domain.ValidatePreferences(p); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.prefs
	if next.Sound != p.Sound {
		next.SoundMutedUntil = 0
	}
	if next.Notifications != p.Notifications {
		next.NotificationsMutedUntil = 0
	}
	next.SoundSource = p.SoundSource
	next.CustomSoundName = p.CustomSoundName
	next.Sound = p.Sound
	next.Notifications = p.Notifications
	next.AutoLogin = p.AutoLogin
	next.Autostart = p.Autostart
	next.MinimizeToTaskbar = p.MinimizeToTaskbar
	next.ChatRowHeight = p.ChatRowHeight
	next.FontSize = p.FontSize
	next.Theme = p.Theme
	next.DayBackground = p.DayBackground
	next.NightBackground = p.NightBackground
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = s.writePreferences(data); err != nil {
		return err
	}
	s.prefs = next
	return nil
}

func (s *Repository) SaveSession(session savedSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	if s.protector == nil {
		return fmt.Errorf("secret protector is required")
	}
	encrypted, err := s.protector.Protect(data)
	if err != nil {
		return err
	}
	return s.write("session.dpapi", encrypted)
}

func (s *Repository) LoadSession() (savedSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var session savedSession
	data, err := os.ReadFile(filepath.Join(s.dir, "session.dpapi"))
	if err != nil {
		return session, err
	}
	if s.protector == nil {
		return session, fmt.Errorf("secret protector is required")
	}
	data, err = s.protector.Unprotect(data)
	if err != nil {
		return session, err
	}
	err = json.Unmarshal(data, &session)
	if err == nil {
		u, e := url.Parse(session.Server)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || session.Token == "" || session.UserID == "" {
			err = fmt.Errorf("Некорректная сохранённая сессия")
		} else if u.Scheme != "https" {
			ip := net.ParseIP(u.Hostname())
			if u.Scheme != "http" || ip == nil || !ip.IsLoopback() {
				err = fmt.Errorf("Небезопасный адрес сохранённой сессии")
			}
		}
	}
	return session, err
}

func (s *Repository) ClearSession() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(filepath.Join(s.dir, "session.dpapi"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Favorites are scoped to both server and user; no token is stored here.
func (s *Repository) FavoritesFor(identity string, channel string, favorite bool) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := map[string]map[string]bool{}
	data, err := os.ReadFile(filepath.Join(s.dir, "favorites.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(data) > 0 {
		if err = json.Unmarshal(data, &all); err != nil {
			return nil, err
		}
	}
	if all[identity] == nil {
		all[identity] = map[string]bool{}
	}
	if channel != "" {
		if favorite {
			all[identity][channel] = true
		} else {
			delete(all[identity], channel)
		}
		data, err = json.Marshal(all)
		if err != nil {
			return nil, err
		}
		if err = s.write("favorites.json", data); err != nil {
			return nil, err
		}
	}
	list := []string{}
	for id, v := range all[identity] {
		if v {
			list = append(list, id)
		}
	}
	sort.Strings(list)
	return list, nil
}

func (s *Repository) SetQuiet(kind string, duration time.Duration, now time.Time) (preferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	valid := false
	for _, d := range quietDurations {
		if d == duration {
			valid = true
		}
	}
	if !valid {
		return s.prefs, fmt.Errorf("Неверный срок отключения")
	}
	until := int64(0)
	if duration < 0 {
		until = -1
	} else if duration > 0 {
		until = now.Add(duration).UnixMilli()
	}
	p := s.prefs
	switch kind {
	case "sound":
		p.Sound = true
		p.SoundMutedUntil = until
	case "notifications":
		p.Notifications = true
		p.NotificationsMutedUntil = until
	default:
		return s.prefs, fmt.Errorf("Неизвестная настройка")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return s.prefs, err
	}
	if err = s.writePreferences(data); err != nil {
		return s.prefs, err
	}
	s.prefs = p
	return p, nil
}

func (s *Repository) NotificationPolicy(identity, channel string, now time.Time) (bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prefs
	enabled := p.Notifications && !muted(p.NotificationsMutedUntil, now) && !s.channelAlerts[identity][channel]
	return enabled, enabled && p.Sound && !muted(p.SoundMutedUntil, now)
}

func (s *Repository) ChannelNotifications(identity, channel string, enabled *bool) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if channel != "" && enabled != nil {
		previous := s.channelAlerts[identity][channel]
		if s.channelAlerts[identity] == nil {
			s.channelAlerts[identity] = map[string]bool{}
		}
		if *enabled {
			delete(s.channelAlerts[identity], channel)
		} else {
			s.channelAlerts[identity][channel] = true
		}
		data, err := json.Marshal(s.channelAlerts)
		if err == nil {
			err = s.write("channel-notifications.json", data)
		}
		if err != nil {
			if previous {
				s.channelAlerts[identity][channel] = true
			} else {
				delete(s.channelAlerts[identity], channel)
			}
			return nil, err
		}
	}
	list := []string{}
	for id, disabled := range s.channelAlerts[identity] {
		if disabled {
			list = append(list, id)
		}
	}
	sort.Strings(list)
	return list, nil
}

// UI selections live in the data directory, independent of the random HTTP port.
// Scope by server AND account to avoid restoring another account's selections.
func (s *Repository) UIStateFor(identity string, next *uiState) (uiState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.configPath != "" {
		return s.portableUIState(identity, next)
	}
	all := map[string]uiState{}
	data, err := os.ReadFile(filepath.Join(s.dir, "ui-state.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return uiState{}, err
	}
	if len(data) > 0 {
		if err = json.Unmarshal(data, &all); err != nil {
			return uiState{}, err
		}
	}
	if all == nil {
		all = map[string]uiState{}
	}
	if next != nil {
		all[identity] = *next
		data, err = json.Marshal(all)
		if err != nil {
			return uiState{}, err
		}
		if err = s.write("ui-state.json", data); err != nil {
			return uiState{}, err
		}
	}
	v := all[identity]
	if !validUIState(v) {
		v = uiState{Filter: "all", View: "all"}
	}
	return v, nil
}

func withoutChat(list []string, id string) []string {
	out := []string{}
	for _, v := range list {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func (s *Repository) ChatListFor(identity, channel, action, folder string) (chatListPreferences, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chatLists == nil {
		s.chatLists = map[string]chatListPreferences{}
	}
	old, existed := s.chatLists[identity]
	next := old
	if channel != "" {
		switch action {
		case "folder":
			next.Folders = maps.Clone(old.Folders)
			if folder == "" {
				delete(next.Folders, channel)
			} else {
				if next.Folders == nil {
					next.Folders = make(map[string]string)
				}
				next.Folders[channel] = folder
			}
		case "pin":
			next.Pinned = append(withoutChat(old.Pinned, channel), channel)
		case "unpin":
			next.Pinned = withoutChat(old.Pinned, channel)
		case "hide":
			next.Hidden = append(withoutChat(old.Hidden, channel), channel)
			next.Pinned = withoutChat(old.Pinned, channel)
		case "show":
			next.Hidden = withoutChat(old.Hidden, channel)
		default:
			return old, fmt.Errorf("invalid chat action")
		}
		s.chatLists[identity] = next
		var err error
		if s.configPath != "" {
			err = s.writePortable(s.prefs, s.uiSelections)
		} else {
			var data []byte
			data, err = json.Marshal(s.chatLists)
			if err == nil {
				err = s.write("chat-lists.json", data)
			}
		}
		if err != nil {
			if existed {
				s.chatLists[identity] = old
			} else {
				delete(s.chatLists, identity)
			}
			return old, err
		}
	}
	return cloneChatList(next), nil
}

func (s *Repository) loadChatLists() {
	if data, err := os.ReadFile(filepath.Join(s.dir, "chat-lists.json")); err == nil {
		_ = json.Unmarshal(data, &s.chatLists)
	}
	if s.chatLists == nil {
		s.chatLists = map[string]chatListPreferences{}
	}
}

type portableDocument struct {
	preferences
	Accounts  map[string]uiState             `json:"accounts,omitempty"`
	ChatLists map[string]chatListPreferences `json:"chat_lists,omitempty"`
}

func (s *Repository) writePortable(p preferences, states map[string]uiState) error {
	data, err := json.MarshalIndent(portableDocument{preferences: p, Accounts: states, ChatLists: s.chatLists}, "", "  ")
	if err != nil {
		return err
	}
	target := &Repository{dir: filepath.Dir(s.configPath)}
	return target.write(filepath.Base(s.configPath), data)
}

func (s *Repository) writePreferences(data []byte) error {
	if s.configPath == "" {
		return s.write("settings.json", data)
	}
	var p preferences
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	return s.writePortable(p, s.uiSelections)
}

func (s *Repository) ConfigurePortable(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := portableDocument{preferences: s.prefs}
	data, err := os.ReadFile(path)
	missing := os.IsNotExist(err)
	if err == nil {
		if err = json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("invalid telegrammost.json: %w", err)
		}
	} else if !missing {
		return err
	}
	p := doc.preferences
	if p.SoundSource == "" {
		p.SoundSource = "builtin"
	}
	if err := domain.ValidatePreferences(p); err != nil {
		return fmt.Errorf("invalid telegrammost.json: %w", err)
	}
	if doc.Accounts == nil {
		doc.Accounts = map[string]uiState{}
		if old, readErr := os.ReadFile(filepath.Join(s.dir, "ui-state.json")); readErr == nil {
			_ = json.Unmarshal(old, &doc.Accounts)
		}
	}
	if doc.ChatLists != nil {
		s.chatLists = doc.ChatLists
	}
	s.configPath = path
	if missing {
		if err = s.writePortable(p, doc.Accounts); err != nil {
			s.configPath = ""
			return err
		}
	}
	s.prefs = p
	s.uiSelections = doc.Accounts
	return nil
}

func (s *Repository) portableUIState(identity string, next *uiState) (uiState, error) {
	if next != nil {
		states := map[string]uiState{}
		for k, v := range s.uiSelections {
			states[k] = v
		}
		states[identity] = *next
		if err := s.writePortable(s.prefs, states); err != nil {
			return uiState{}, err
		}
		s.uiSelections = states
	}
	v := s.uiSelections[identity]
	if !validUIState(v) {
		v = uiState{Filter: "all", View: "all"}
	}
	return v, nil
}

func cloneChatList(v chatListPreferences) chatListPreferences {
	v.Folders = maps.Clone(v.Folders)
	v.Pinned = append([]string(nil), v.Pinned...)
	v.Hidden = append([]string(nil), v.Hidden...)
	return v
}
