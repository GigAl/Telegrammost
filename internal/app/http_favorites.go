package app

import (
	"encoding/json"
	"net/http"
)

func (a *app) favorites(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	base, uid := a.base, a.userID
	a.mu.RUnlock()
	if uid == "" {
		http.Error(w, "Сначала войдите в Mattermost", 401)
		return
	}
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	var input struct {
		Channel  string `json:"channel_id"`
		Favorite bool   `json:"favorite"`
	}
	if r.Method == "POST" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || !channelIDPattern.MatchString(input.Channel) {
			http.Error(w, "Invalid channel", 400)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	list, err := a.store.FavoritesFor(base+"\n"+uid, input.Channel, input.Favorite)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"favorites": list})
}
