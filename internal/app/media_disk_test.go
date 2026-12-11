package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMediaDiskRestartExpiryAndAccountIsolation(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Disposition", `inline; filename="clip.mp4"`)
		io.WriteString(w, "video-data")
	}))
	defer server.Close()
	dir := t.TempDir()
	a := &app{base: server.URL, token: "private", userID: "one", client: server.Client(), mediaDisk: &mediaDiskCache{dir: dir}}
	get := func() {
		t.Helper()
		w := httptest.NewRecorder()
		a.proxy(w, httptest.NewRequest("GET", "/api/mm/files/file", nil))
		if w.Code != 200 || w.Body.String() != "video-data" || w.Header().Get("Content-Type") != "video/mp4" {
			t.Fatalf("bad media: %d %q", w.Code, w.Body.String())
		}
	}
	get()
	// Recreate the cache and change the session token, as after restarting/logging in.
	a.mediaDisk = &mediaDiskCache{dir: dir}
	a.token = "new-token"
	get()
	if calls != 1 {
		t.Fatal("restart downloaded again", calls)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/mm/files/file", nil)
	r.Header.Set("Range", "bytes=0-4")
	a.proxy(w, r)
	if w.Code != 206 || w.Body.String() != "video" {
		t.Fatal("cached video range failed", w.Code, w.Body.String())
	}
	a.userID = "two"
	get()
	if calls != 2 {
		t.Fatal("accounts shared media")
	}
	if a.mediaDisk.key(server.URL, "one", "files/file") == a.mediaDisk.key(server.URL+"/other", "one", "files/file") {
		t.Fatal("servers share cache")
	}
	a.userID = "one"
	key := a.mediaDisk.key(a.base, a.userID, "files/file")
	old := time.Now().Add(-mediaRetention)
	if err := os.Chtimes(key, old, old); err != nil {
		t.Fatal(err)
	}
	a.mediaDisk.prune(time.Now())
	if _, err := os.Stat(key); !os.IsNotExist(err) {
		t.Fatal("expired file retained", err)
	}
	get()
	if calls != 3 {
		t.Fatal("expired media not refreshed")
	}
	a.token = ""
	w = httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("GET", "/api/mm/files/file", nil))
	if w.Code != 401 {
		t.Fatal("cache accessible signed out")
	}
}

func TestMediaDiskDoesNotCacheErrorsOrIncompleteBodies(t *testing.T) {
	c := &mediaDiskCache{dir: t.TempDir()}
	key := c.key("server", "user", "files/file")
	for _, tc := range []struct {
		status int
		size   int64
	}{{403, 3}, {200, 100}} {
		res := &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": []string{"image/png"}}, Body: io.NopCloser(strings.NewReader("bad")), ContentLength: tc.size}
		c.copy(httptest.NewRecorder(), res, key, "files/file")
		if _, err := os.Stat(key); !os.IsNotExist(err) {
			t.Fatal("cached failed response", err)
		}
	}
}
