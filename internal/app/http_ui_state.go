package app

import (
	"encoding/json"
	"net/http"
)

func (a *app) uiState(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	base, uid := a.base, a.userID
	a.mu.RUnlock()
	if uid == "" {
		http.Error(w, "Sign in first", 401)
		return
	}
	if a.store == nil {
		http.Error(w, "Storage unavailable", 503)
		return
	}
	var next *uiState
	if r.Method == "POST" {
		var input uiState
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || !validUIState(input) {
			http.Error(w, "Invalid UI state", 400)
			return
		}
		next = &input
	} else if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	v, err := a.store.UIStateFor(base+"\n"+uid, next)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, v)
}
