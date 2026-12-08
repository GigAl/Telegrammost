package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdvancedAPIAndProfileScope(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer private" {
			t.Error("missing auth")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"POST", "users/status/ids", `["anna"]`, 200},
		{"GET", "users/anna/status", "", 200},
		{"POST", "teams/team/posts/search", `{"terms":"old","page":0}`, 200},
		{"POST", "posts/post1/pin", `{}`, 200},
		{"POST", "posts/post1/unpin", `{}`, 200},
		{"PUT", "users/me/patch", `{"first_name":"Test","last_name":"User","nickname":"nick","position":"Developer"}`, 200},
		{"PUT", "users/other/patch", `{}`, 403},
		{"PUT", "users/me/patch", `{"auth_service":"email"}`, 400},
		{"PUT", "users/me/patch", `{"password":"secret"}`, 400},
	} {
		w := httptest.NewRecorder()
		a.proxy(w, httptest.NewRequest(tc.method, "/api/mm/"+tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Fatalf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	if calls != 6 {
		t.Fatal("rejected profile request reached server", calls)
	}
}

func TestDeleteOwnMessageOnly(t *testing.T) {
	author := "me"
	deletes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" {
			t.Error("missing authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "DELETE" {
			deletes++
			w.Write([]byte(`{"status":"OK"}`))
			return
		}
		w.Write([]byte(`{"id":"post1","user_id":"` + author + `"}`))
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
	for _, tc := range []struct {
		author string
		code   int
	}{{"me", 200}, {"anna", 403}} {
		author = tc.author
		w := httptest.NewRecorder()
		a.proxy(w, httptest.NewRequest("DELETE", "/api/mm/posts/post1", nil))
		if w.Code != tc.code {
			t.Fatalf("delete author %s: %d %s", author, w.Code, w.Body.String())
		}
	}
	if deletes != 1 {
		t.Fatal("another user's message was deleted", deletes)
	}
}
