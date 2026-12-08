package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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
	if author := socketText(data, "sender_name"); author != "" {
		body = author + ": " + body
	}
	a.desktop.NotifyIncoming(title, body, sound, c.base+"\n"+c.user, p.ChannelID, p.ID)
}
