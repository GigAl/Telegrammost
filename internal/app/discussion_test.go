package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscussionProxyPreservesThreadAndExactParent(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing upstream credentials")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v4/posts/reply/thread":
			_, _ = w.Write([]byte(`{"order":["reply","root"],"posts":{"root":{"id":"root","channel_id":"room","message":"Start"},"reply":{"id":"reply","channel_id":"room","root_id":"root","props":{"telegrammost_parent_id":"first"}}}}`))
		case r.Method == "POST" && r.URL.Path == "/api/v4/posts":
			var payload struct {
				Root  string            `json:"root_id"`
				Props map[string]string `json:"props"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload.Root != "root" || payload.Props["telegrammost_parent_id"] != "reply" {
				t.Errorf("reply links were lost: %+v", payload)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"sent","root_id":"root","props":{"telegrammost_parent_id":"reply"}}`))
		default:
			t.Errorf("unexpected request (opening a thread must not mark it read): %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "test-token", userID: "me", client: server.Client()}
	w := httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("GET", "/api/mm/posts/reply/thread", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"telegrammost_parent_id":"first"`) || !strings.Contains(w.Body.String(), `"id":"root"`) {
		t.Fatal("thread response lost history or nesting", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("POST", "/api/mm/posts", strings.NewReader(`{"channel_id":"room","message":"Answer","root_id":"root","props":{"telegrammost_parent_id":"reply"}}`)))
	if w.Code != http.StatusCreated || calls != 2 {
		t.Fatal("reply failed", w.Code, w.Body.String(), calls)
	}
}
