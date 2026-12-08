package app

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Serve only a configured image, never an arbitrary URL-supplied file path.
func (a *app) background(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	p := a.store.Preferences()
	name := p.DayBackground
	if r.URL.Query().Get("theme") == "dark" {
		name = p.NightBackground
	}
	if name == "" {
		http.NotFound(w, r)
		return
	}
	if !filepath.IsAbs(name) {
		base := a.store.ConfigurationDir()
		name = filepath.Join(base, name)
	}
	f, err := os.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() > 20<<20 {
		http.Error(w, "Image too large", 400)
		return
	}
	data := make([]byte, info.Size())
	if _, err = f.ReadAt(data, 0); err != nil {
		http.Error(w, "Image unavailable", 400)
		return
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") || mime == "image/svg+xml" {
		http.Error(w, "Expected a raster image", 400)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, filepath.Base(name), info.ModTime(), bytes.NewReader(data))
}
