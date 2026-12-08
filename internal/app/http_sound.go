package app

import (
	"io"
	"net/http"
)

func (a *app) customSound(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAudioBytes))
	if err != nil {
		http.Error(w, "Максимум 2 МБ", 400)
		return
	}
	if err = validateAudio(data); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	err = a.store.SaveCustomAudio(data)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
