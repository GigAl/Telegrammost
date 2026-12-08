package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"telegrammost/internal/domain"
)

func (a *app) settings(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	if r.Method == "GET" {
		writeJSON(w, a.store.Preferences())
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	p := a.store.Preferences()
	old := p
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		http.Error(w, "Invalid settings", 400)
		return
	}
	if err := domain.ValidatePreferences(p); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if p.SoundSource == "file" {
		if _, err := a.store.ReadCustomAudio(); err != nil {
			http.Error(w, "Выберите WAV-файл звука", 400)
			return
		}
	}
	if p.Autostart != old.Autostart {
		if err := setAutostart(p.Autostart); err != nil {
			fail(w, err)
			return
		}
	}
	if err := a.store.SaveSettings(p); err != nil {
		if p.Autostart != old.Autostart {
			_ = setAutostart(old.Autostart)
		}
		fail(w, err)
		return
	}
	if !p.AutoLogin {
		if err := a.store.ClearSession(); err != nil {
			fail(w, err)
			return
		}
	} else {
		a.mu.RLock()
		s := savedSession{Server: a.base, Token: a.token, UserID: a.userID}
		a.mu.RUnlock()
		if s.Token != "" {
			if err := a.store.SaveSession(s); err != nil {
				fail(w, err)
				return
			}
		}
	}
	writeJSON(w, a.store.Preferences())
}

func (a *app) session(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	a.mu.RLock()
	base, token := a.base, a.token
	a.mu.RUnlock()
	if token == "" {
		writeJSON(w, map[string]bool{"authenticated": false})
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", base+"/api/v4/users/me", nil)
	if err != nil {
		fail(w, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := a.client.Do(req)
	if err != nil {
		fail(w, err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		a.mu.Lock()
		if a.token == token {
			a.base = ""
			a.token = ""
			a.userID = ""
		}
		a.mu.Unlock()
		if a.store != nil {
			_ = a.store.ClearSession()
		}
		a.authChanged()
		writeJSON(w, map[string]bool{"authenticated": false})
		return
	}
	if res.StatusCode != 200 {
		copyResponse(w, res)
		return
	}
	var user map[string]any
	if err = json.NewDecoder(res.Body).Decode(&user); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"authenticated": true, "user": user, "server": base})
}

func (a *app) desktopAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	switch strings.TrimPrefix(r.URL.Path, "/api/desktop/") {
	case "hide":
		if a.desktop == nil {
			http.Error(w, "Трей доступен при запуске EXE", 503)
			return
		}
		a.desktop.Command(desktopHide)
	case "quit":
		if a.desktop == nil {
			http.Error(w, "Завершение доступно при запуске EXE", 503)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		a.desktop.Command(desktopExit)
		return
	case "active":
		var v struct {
			Channel string `json:"channel"`
			Focused bool   `json:"focused"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&v); err != nil {
			http.Error(w, "Invalid activity", 400)
			return
		}
		a.mu.Lock()
		if v.Focused && (a.desktop == nil || a.desktop.IsForeground()) {
			a.activeChannel = v.Channel
		} else {
			a.activeChannel = ""
		}
		a.mu.Unlock()
	case "test-notification":
		if a.desktop == nil {
			http.Error(w, "Трей доступен при запуске EXE", 503)
			return
		}
		p := a.store.Preferences()
		a.desktop.Notify("Telegrammost", "Проверка уведомлений и звука", p.Sound)
	case "notice":
		target := domain.NoticeTarget{}
		if a.desktop != nil {
			credentials := a.credentials()
			target = a.desktop.PendingTarget(credentials.base, credentials.user)
		}
		writeJSON(w, target)
		return
	case "notice-ack":
		var input struct {
			ID uint64 `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || input.ID == 0 {
			http.Error(w, "Invalid notice", 400)
			return
		}
		if a.desktop != nil {
			credentials := a.credentials()
			a.desktop.AcknowledgeNotice(input.ID, credentials.base, credentials.user)
		}
	default:
		http.NotFound(w, r)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
