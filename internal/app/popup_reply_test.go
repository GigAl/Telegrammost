package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEditOwnMessage(t *testing.T) {
	author := "me"
	puts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			puts++
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["message"] != "changed" || len(body) != 1 {
				t.Errorf("invalid edit: %v", body)
			}
			writeJSON(w, body)
			return
		}
		writeJSON(w, map[string]string{"id": "post1", "user_id": author})
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
	for _, tc := range []struct {
		author, body string
		code         int
	}{
		{"me", `{"message":"changed"}`, 200}, {"anna", `{"message":"changed"}`, 403},
		{"me", `{"message":" "}`, 400}, {"me", `{"message":"changed","user_id":"anna"}`, 400},
	} {
		author = tc.author
		w := httptest.NewRecorder()
		a.proxy(w, httptest.NewRequest("PUT", "/api/mm/posts/post1/patch", strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Fatalf("%s: %d %s", tc.body, w.Code, w.Body.String())
		}
	}
	if puts != 1 {
		t.Fatal("unexpected edit count", puts)
	}
}
func TestPopupReplyUsesOriginalThreadAndIdentity(t *testing.T) {
	root := ""
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" {
			t.Error("missing auth")
		}
		if r.Method == "GET" {
			writeJSON(w, map[string]string{"id": "post1", "channel_id": "room1", "root_id": root})
			return
		}
		posts++
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		expected := root
		if expected == "" {
			expected = "post1"
		}
		if body["root_id"] != expected || body["channel_id"] != "room1" || body["message"] != "reply" {
			t.Errorf("invalid reply: %v", body)
		}
		w.WriteHeader(201)
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
	for _, v := range []string{"", "thread1"} {
		root = v
		if err := a.replyFromPopup(server.URL+"\nme", "room1", "post1", "reply"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.replyFromPopup(server.URL+"\nother", "room1", "post1", "reply"); err == nil {
		t.Fatal("accepted old identity")
	}
	if err := a.replyFromPopup(server.URL+"\nme", "otherroom", "post1", "reply"); err == nil {
		t.Fatal("accepted wrong channel")
	}
	if posts != 2 {
		t.Fatal(posts)
	}
}
