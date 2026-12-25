package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (a *app) replyFromPopup(identity, channel, postID, text string) error {
	c := a.credentials()
	if c.token == "" || c.user == "" || identity != c.base+"\n"+c.user {
		return fmt.Errorf("Сессия изменилась. Откройте чат и войдите снова")
	}
	if !channelIDPattern.MatchString(channel) || !channelIDPattern.MatchString(postID) || strings.TrimSpace(text) == "" {
		return fmt.Errorf("Некорректный ответ")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var original struct {
		ID      string `json:"id"`
		Channel string `json:"channel_id"`
		Root    string `json:"root_id"`
		Deleted int64  `json:"delete_at"`
	}
	if err := a.fetchMM(ctx, c.base, c.token, "posts/"+postID, &original); err != nil {
		return err
	}
	if original.ID != postID || original.Channel != channel || original.Deleted != 0 || !a.currentCredentials(c) {
		return fmt.Errorf("Сообщение или сессия изменились")
	}
	root := original.Root
	if root == "" {
		root = postID
	}
	body, _ := json.Marshal(map[string]string{"channel_id": channel, "root_id": root, "message": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v4/posts", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Mattermost HTTP %d", res.StatusCode)
	}
	return nil
}
