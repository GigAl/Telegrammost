package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateEndpointsAreGuarded(t *testing.T) {
	a := &app{host: "127.0.0.1:1234", secret: "local-key"}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", a.version)
	mux.HandleFunc("/api/updates", a.checkUpdates)
	for _, tt := range []struct {
		path, method, key string
		want              int
	}{
		{"/api/version", "GET", "", 403}, {"/api/updates", "POST", "", 403},
		{"/api/version", "GET", "local-key", 200}, {"/api/version", "POST", "local-key", 405},
		{"/api/updates", "GET", "local-key", 405}, {"/api/updates", "POST", "local-key", 503},
	} {
		r := httptest.NewRequest(tt.method, "http://"+a.host+tt.path, nil)
		r.Header.Set("X-App-Key", tt.key)
		w := httptest.NewRecorder()
		a.guard(mux).ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%s %s: %d %s", tt.method, tt.path, w.Code, w.Body)
		}
	}
}
