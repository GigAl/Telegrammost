package app

import (
	"encoding/json"
	"net/http"
	"time"
)

func (a *app) quiet(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	var input struct {
		Kind    string `json:"kind"`
		Minutes int    `json:"minutes"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil {
		http.Error(w, "Invalid pause", 400)
		return
	}
	switch input.Minutes {
	case -1, 0, 10, 60, 240, 480:
	default:
		http.Error(w, "Invalid pause duration", 400)
		return
	}
	duration := time.Duration(input.Minutes) * time.Minute
	if input.Minutes == -1 {
		duration = -1
	}
	p, err := a.store.SetQuiet(input.Kind, duration, time.Now())
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	writeJSON(w, p)
}

func (a *app) channelNotifications(w http.ResponseWriter, r *http.Request) {
	c := a.credentials()
	if c.user == "" || c.token == "" {
		http.Error(w, "Сначала войдите в Mattermost", 401)
		return
	}
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	var input struct {
		Channel string `json:"channel_id"`
		Enabled *bool  `json:"enabled"`
	}
	if r.Method == "POST" {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || !channelIDPattern.MatchString(input.Channel) || input.Enabled == nil {
			http.Error(w, "Invalid channel notification setting", 400)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	list, err := a.store.ChannelNotifications(c.base+"\n"+c.user, input.Channel, input.Enabled)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"disabled_channels": list})
	if r.Method == "POST" {
		a.requestUnreadRefresh()
	}
}
