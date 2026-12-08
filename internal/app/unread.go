package app

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"time"
)

func (a *app) requestUnreadRefresh() {
	if a.unreadWake == nil {
		return
	}
	select {
	case a.unreadWake <- struct{}{}:
	default:
	}
}

// Reconcile on account/read/mute/WebSocket changes, never on a polling timer.
// A single worker and a short debounce merge bursts of events.
func (a *app) runUnreadMonitor(ctx context.Context) {
	if a.desktop == nil || a.unreadWake == nil {
		return
	}
	a.requestUnreadRefresh()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.unreadWake:
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		select {
		case <-a.unreadWake:
		default:
		}
		c := a.credentials()
		if c.token == "" || c.user == "" {
			a.desktop.SetUnread(false)
			continue
		}
		work, cancel := context.WithTimeout(ctx, 20*time.Second)
		unread, err := a.hasUnreadMessages(work, c)
		cancel()
		if !a.currentCredentials(c) {
			a.requestUnreadRefresh()
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("tray unread refresh failed: %v", err)
			}
			continue
		}
		a.desktop.SetUnread(unread)
	}
}

func (a *app) hasUnreadMessages(ctx context.Context, c liveCredentials) (bool, error) {
	var teams []struct {
		ID string `json:"id"`
	}
	if err := a.fetchMM(ctx, c.base, c.token, "users/me/teams", &teams); err != nil {
		return false, err
	}
	disabled := map[string]bool{}
	if a.store != nil {
		list, err := a.store.ChannelNotifications(c.base+"\n"+c.user, "", nil)
		if err != nil {
			return false, err
		}
		for _, id := range list {
			disabled[id] = true
		}
	}
	var lastError error
	for _, team := range teams {
		prefix := "users/me/teams/" + url.PathEscape(team.ID) + "/channels"
		var channels []struct {
			ID      string `json:"id"`
			Total   int64  `json:"total_msg_count"`
			Deleted int64  `json:"delete_at"`
		}
		var members []struct {
			ID   string `json:"channel_id"`
			Read int64  `json:"msg_count"`
		}
		if err := a.fetchMM(ctx, c.base, c.token, prefix, &channels); err != nil {
			lastError = err
			continue
		}
		if err := a.fetchMM(ctx, c.base, c.token, prefix+"/members", &members); err != nil {
			lastError = err
			continue
		}
		read := map[string]int64{}
		for _, m := range members {
			read[m.ID] = m.Read
		}
		for _, ch := range channels {
			if count, ok := read[ch.ID]; ok && ch.Deleted == 0 && !disabled[ch.ID] && ch.Total > count {
				return true, nil
			}
		}
	}
	if lastError != nil {
		return false, fmt.Errorf("unread membership sync: %w", lastError)
	}
	return false, nil
}
