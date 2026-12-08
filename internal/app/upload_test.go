package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type uploadZeros struct{}

func (uploadZeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestUploadStreams200MiBAndKeepsOtherRequestsBounded(t *testing.T) {
	const size = int64(200 << 20)
	var received int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v4/files" || r.Header.Get("Authorization") != "Bearer token" {
			t.Error("invalid upload destination")
		}
		var err error
		received, err = io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"file_infos":[{"id":"uploaded"}]}`))
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "token", userID: "me", client: server.Client()}
	r := httptest.NewRequest("POST", "/api/mm/files", io.LimitReader(uploadZeros{}, size))
	r.ContentLength = size
	w := httptest.NewRecorder()
	a.proxy(w, r)
	if w.Code != 200 || received != size {
		t.Fatalf("200 MiB upload failed: status=%d received=%d body=%s", w.Code, received, w.Body)
	}
	for _, tc := range []struct {
		path string
		size int64
	}{{"posts", 51 << 20}, {"files", (2 << 30) + (2 << 20)}} {
		r := httptest.NewRequest("POST", "/api/mm/"+tc.path, nil)
		r.ContentLength = tc.size
		w := httptest.NewRecorder()
		a.proxy(w, r)
		if w.Code != 413 {
			t.Fatalf("%s oversized request was not rejected: %d", tc.path, w.Code)
		}
	}
}
