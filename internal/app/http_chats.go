package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (a *app) chatList(w http.ResponseWriter, r *http.Request) {
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	c := a.credentials()
	if c.user == "" {
		http.Error(w, "Sign in first", 401)
		return
	}
	var input struct {
		Channel string  `json:"channel_id"`
		Folder  *string `json:"folder"`
		Action  string  `json:"action"`
	}
	var folder string
	if r.Method == "POST" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil ||
			!channelIDPattern.MatchString(input.Channel) {
			http.Error(w, "Некорректный запрос", http.StatusBadRequest)
			return
		}
		switch input.Action {
		case "folder":
			const maxFolderLength = 48
			if input.Folder == nil || utf8.RuneCountInString(*input.Folder) > maxFolderLength {
				http.Error(w, "Некорректное название папки", http.StatusBadRequest)
				return
			}
			folder = strings.TrimSpace(*input.Folder)
		case "pin", "unpin", "hide", "show":
		default:
			http.Error(w, "Неизвестное действие с чатом", http.StatusBadRequest)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	state, err := a.store.ChatListFor(c.base+"\n"+c.user, input.Channel, input.Action, folder)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, state)
}

func (a *app) leaveChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	c := a.credentials()
	if c.user == "" || c.token == "" {
		http.Error(w, "Sign in first", 401)
		return
	}
	var input struct {
		Channel string `json:"channel_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || !channelIDPattern.MatchString(input.Channel) {
		http.Error(w, "Invalid channel", 400)
		return
	}
	var channel mmChannel
	if err := a.fetchMM(r.Context(), c.base, c.token, "channels/"+input.Channel, &channel); err != nil {
		fail(w, err)
		return
	}
	if channel.ID != input.Channel || (channel.Type != "O" && channel.Type != "P") {
		http.Error(w, "Личную переписку можно только убрать из списка", 400)
		return
	}
	if !a.currentCredentials(c) {
		http.Error(w, "Session changed", 403)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), "DELETE", c.base+"/api/v4/channels/"+input.Channel+"/members/"+c.user, nil)
	if err != nil {
		fail(w, err)
		return
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	response, err := a.client.Do(request)
	if err != nil {
		fail(w, err)
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 65536))
		var errorBody struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(data, &errorBody)
		if errorBody.Message == "" {
			errorBody.Message = "Сервер не разрешил покинуть канал"
		}
		http.Error(w, errorBody.Message, response.StatusCode)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
