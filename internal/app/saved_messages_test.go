package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSavedMessagesServerContract(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer private" {
			t.Error("missing account authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "PUT" || r.Method == "POST" {
			var preferences []map[string]string
			if err := json.NewDecoder(r.Body).Decode(&preferences); err != nil {
				t.Fatal(err)
			}
			if len(preferences) != 1 || preferences[0]["user_id"] != "me" || preferences[0]["category"] != "flagged_post" || preferences[0]["name"] != "post1" || preferences[0]["value"] != "true" {
				t.Errorf("unexpected preference: %+v", preferences)
			}
		}
		if r.URL.Path == "/api/v4/users/me/posts/flagged" && (r.URL.Query().Get("page") != "2" || r.URL.Query().Get("per_page") != "50") {
			t.Errorf("wrong pagination: %s", r.URL)
		}
		w.Write([]byte(`{"status":"OK"}`))
	}))
	defer server.Close()
	a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
	for _, tc := range []struct{ method, query, body string }{
		{"GET", "?ids=1", ""}, {"GET", "?page=2", ""},
		{"PUT", "", `{"post_id":"post1"}`}, {"DELETE", "", `{"post_id":"post1"}`},
	} {
		w := httptest.NewRecorder()
		a.savedMessages(w, httptest.NewRequest(tc.method, "/api/saved-messages"+tc.query, strings.NewReader(tc.body)))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", tc.method, w.Code, w.Body)
		}
	}
	if calls != 4 {
		t.Fatal("missing server calls", calls)
	}
}

func TestSavedMessagesRejectInvalidAndOtherAccountInput(t *testing.T) {
	a := &app{token: "private", userID: "me"}
	for _, tc := range []struct {
		method, query, body string
		code                int
	}{
		{"POST", "", `{}`, 405}, {"GET", "?page=-1", "", 400}, {"GET", "?page=nope", "", 400},
		{"PUT", "", `{"post_id":"../bad"}`, 400}, {"DELETE", "", `{}`, 400},
		{"PUT", "", `{"post_id":"post1","user_id":"other"}`, 400},
		{"PUT", "", `{"post_id":"post1","category":"other"}`, 400},
	} {
		w := httptest.NewRecorder()
		a.savedMessages(w, httptest.NewRequest(tc.method, "/api/saved-messages"+tc.query, strings.NewReader(tc.body)))
		if w.Code != tc.code {
			t.Fatalf("%s %s: %d", tc.method, tc.query, w.Code)
		}
	}
	a.token = ""
	w := httptest.NewRecorder()
	a.savedMessages(w, httptest.NewRequest("GET", "/api/saved-messages", nil))
	if w.Code != 401 {
		t.Fatal("anonymous saved messages permitted")
	}
}

func TestSavedMessagesDoesNotReturnPreviousAccountResponse(t *testing.T) {
	a := &app{token: "private", userID: "me"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.userID = "other"
		a.mu.Unlock()
		w.Write([]byte(`{"secret":"old account"}`))
	}))
	defer server.Close()
	a.base, a.client = server.URL, server.Client()
	w := httptest.NewRecorder()
	a.savedMessages(w, httptest.NewRequest("GET", "/api/saved-messages", nil))
	if w.Code != 409 || strings.Contains(w.Body.String(), "old account") {
		t.Fatalf("old account response leaked: %d %s", w.Code, w.Body)
	}
}

func TestSavedMessagesEmptyCategoryAndRealErrors(t *testing.T) {
	for _, tc := range []struct {
		name, query, body string
		status, want      int
	}{
		{"first saved message", "?ids=1", `{"id":"api.preference.preferences_category.get.app_error","message":"Невозможно получить настройки пользователя."}`, 404, 200},
		{"missing route", "?ids=1", `{"id":"api.context.404.app_error"}`, 404, 404},
		{"permission error", "?ids=1", `{"id":"api.preference.preferences_category.get.app_error"}`, 403, 403},
		{"database error", "?ids=1", `{"id":"app.preference.get_category.app_error"}`, 500, 500},
		{"not a category read", "?page=0", `{"id":"api.preference.preferences_category.get.app_error"}`, 404, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()
			a := &app{base: server.URL, token: "private", userID: "me", client: server.Client()}
			w := httptest.NewRecorder()
			a.savedMessages(w, httptest.NewRequest("GET", "/api/saved-messages"+tc.query, nil))
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body)
			}
			if tc.want == 200 {
				if strings.TrimSpace(w.Body.String()) != "[]" {
					t.Fatalf("empty category must be an empty array: %s", w.Body)
				}
			} else if w.Body.String() != tc.body {
				t.Fatal("real upstream error was hidden")
			}
		})
	}
}
