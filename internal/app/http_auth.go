package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	var input struct {
		Server   string `json:"server"`
		Login    string `json:"login"`
		Password string `json:"password"`
		Token    string `json:"token"`
		MFA      string `json:"mfa"`
		Remember *bool  `json:"remember"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&input); err != nil {
		http.Error(w, "Invalid JSON", 400)
		return
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(input.Server), "/"))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		http.Error(w, "Укажите URL сервера: https://mattermost.example.com", 400)
		return
	}
	// Never send credentials over plaintext to a remote server.
	if u.Scheme == "http" {
		ip := net.ParseIP(u.Hostname())
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "Для удалённого Mattermost требуется HTTPS. HTTP разрешён только для loopback IP (127.0.0.1 или ::1).", 400)
			return
		}
	}
	base := strings.TrimRight(u.String(), "/")
	token := strings.TrimSpace(input.Token)
	if token == "" {
		body, _ := json.Marshal(map[string]string{"login_id": input.Login, "password": input.Password, "token": input.MFA})
		req, err := http.NewRequestWithContext(r.Context(), "POST", base+"/api/v4/users/login", bytes.NewReader(body))
		if err != nil {
			http.Error(w, "Некорректный адрес сервера", 400)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := a.client.Do(req)
		if err != nil {
			fail(w, err)
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			copyResponse(w, res)
			return
		}
		token = res.Header.Get("Token")
		if token == "" {
			fail(w, fmt.Errorf("Сервер не вернул токен сессии"))
			return
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", base+"/api/v4/users/me", nil)
	if err != nil {
		http.Error(w, "Некорректный адрес сервера", 400)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := a.client.Do(req)
	if err != nil {
		fail(w, err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == 200 {
		body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		if err != nil {
			fail(w, err)
			return
		}
		var user struct {
			ID string `json:"id"`
		}
		if err = json.Unmarshal(body, &user); err != nil || user.ID == "" {
			fail(w, fmt.Errorf("Сервер не вернул пользователя"))
			return
		}
		a.mu.Lock()
		a.base = base
		a.token = token
		a.userID = user.ID
		a.mu.Unlock()
		if a.store != nil {
			prefs := a.store.Preferences()
			if input.Remember != nil {
				prefs.AutoLogin = *input.Remember
				if err = a.store.SavePreferences(prefs); err != nil {
					fail(w, err)
					return
				}
			}
			if prefs.AutoLogin {
				err = a.store.SaveSession(savedSession{Server: base, Token: token, UserID: user.ID})
			} else {
				err = a.store.ClearSession()
			}
			if err != nil {
				fail(w, fmt.Errorf("Не удалось сохранить автовход: %w", err))
				return
			}
		}
		a.authChanged()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
		return
	}
	copyResponse(w, res)
}
