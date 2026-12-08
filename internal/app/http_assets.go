package app

import (
	"net/http"
	"time"
)

func (a *app) logoStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]string{"variant": seasonalLogo(time.Now())})
}

func (a *app) logoImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	extension, mime := "png", "image/png"
	if r.URL.Path == "/app.ico" {
		extension, mime = "ico", "image/x-icon"
	}
	data, err := seasonalAsset(seasonalLogo(time.Now()), extension)
	if err != nil {
		http.Error(w, "Logo unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "HEAD" {
		_, _ = w.Write(data)
	}
}
