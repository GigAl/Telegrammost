package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (a *app) fetchMM(ctx context.Context, base, token, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/v4/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Mattermost HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (a *app) notifyIncoming(c liveCredentials, p mmPost, data map[string]json.RawMessage) {
	if a.desktop == nil || a.store == nil || p.UserID == c.user || p.Deleted != 0 || p.Type != "" || !a.currentCredentials(c) {
		return
	}
	enabled, sound := a.store.NotificationPolicy(c.base+"\n"+c.user, p.ChannelID, time.Now())
	if !enabled {
		return
	}
	a.mu.RLock()
	active := a.activeChannel
	a.mu.RUnlock()
	if active == p.ChannelID && a.desktop.IsForeground() {
		return
	}
	title := socketText(data, "channel_display_name")
	if title == "" {
		title = socketText(data, "channel_name")
	}
	if title == "" {
		title = "Новое сообщение"
	}
	if socketText(data, "channel_type") == "D" {
		title = "Личное сообщение"
	}
	body := strings.Join(strings.Fields(p.Message), " ")
	if body == "" {
		body = "Вложение"
	}
	author, avatar := a.notificationSender(c, p.UserID, socketText(data, "sender_name"))
	if !a.currentCredentials(c) {
		return
	}
	if author != "" {
		body = author + ": " + body
	}
	a.desktop.NotifyIncoming(title, body, sound, c.base+"\n"+c.user, p.ChannelID, p.ID, avatar)
}

// Resolve the same full name used by the chat, and fetch the picture with server credentials.
func (a *app) notificationSender(c liveCredentials, userID, fallback string) (string, []byte) {
	if a.client == nil || userID == "" {
		return fallback, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	path := "users/" + url.PathEscape(userID)
	var user struct {
		First    string `json:"first_name"`
		Last     string `json:"last_name"`
		Username string `json:"username"`
	}
	if a.fetchMM(ctx, c.base, c.token, path, &user) == nil {
		if name := strings.TrimSpace(user.First + " " + user.Last); name != "" {
			fallback = name
		} else if user.Username != "" {
			fallback = user.Username
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+"/api/v4/"+path+"/image", nil)
	if err != nil {
		return fallback, nil
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := a.client.Do(req)
	if err != nil {
		return fallback, nil
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fallback, nil
	}
	picture, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(picture) > 2<<20 {
		return fallback, nil
	}
	return fallback, picture
}
