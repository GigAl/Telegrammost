package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

const presencePollInterval = 5 * time.Second
const presenceIdleTimeout = 5 * time.Minute
const presenceHeartbeat = time.Minute

type presenceSource interface {
	Presence() (time.Duration, bool, error)
	PresenceChanges() <-chan struct{}
}

type presenceSync struct {
	credentials liveCredentials
	status      string
	confirmedAt time.Time
}

func (a *app) runPresenceMonitor(ctx context.Context) {
	source, ok := a.desktop.(presenceSource)
	if !ok { // Headless development mode never changes a real user's status.
		return
	}
	ticker := time.NewTicker(presencePollInterval)
	defer ticker.Stop()
	state := &presenceSync{}
	var lastError time.Time
	for {
		if err := a.syncPresence(ctx, source, state, time.Now()); err != nil && ctx.Err() == nil {
			if time.Since(lastError) >= time.Minute {
				log.Printf("presence: %v", err)
				lastError = time.Now()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-source.PresenceChanges():
		}
	}
}

func (a *app) syncPresence(ctx context.Context, source presenceSource, state *presenceSync, now time.Time) error {
	c := a.credentials()
	if c != state.credentials {
		*state = presenceSync{credentials: c}
	}
	if c.token == "" || c.user == "" || ctx.Err() != nil {
		return nil
	}
	idle, unavailable, err := source.Presence()
	if err != nil {
		return err // Never infer online from a failed Windows API call.
	}
	status := "online"
	if unavailable || idle >= presenceIdleTimeout {
		status = "away"
	}
	if status == state.status && (status == "away" || now.Sub(state.confirmedAt) < presenceHeartbeat) {
		return nil
	}
	if !a.currentCredentials(c) {
		return nil
	}
	body, _ := json.Marshal(map[string]string{"user_id": c.user, "status": status})
	requestCtx, cancel := context.WithTimeout(ctx, presencePollInterval)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPut,
		c.base+"/api/v4/users/"+url.PathEscape(c.user)+"/status", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("Mattermost status request failed")
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 65536))
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Mattermost status HTTP %d", res.StatusCode)
	}
	if a.currentCredentials(c) {
		state.status, state.confirmedAt = status, now
		if a.live != nil {
			a.live.publish(liveEvent{Type: "status_change", Data: map[string]string{"user_id": c.user, "status": status}})
		}
	}
	return nil
}
