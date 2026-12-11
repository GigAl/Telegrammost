package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNotificationSenderFullNameAndAvatar(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing authentication")
		}
		switch r.URL.Path {
		case "/api/v4/users/anna":
			w.Write([]byte(`{"first_name":"Анна","last_name":"Иванова","username":"anna.system"}`))
		case "/api/v4/users/anna/image":
			w.Write([]byte("picture"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a := &app{client: server.Client()}
	name, picture := a.notificationSender(liveCredentials{base: server.URL, token: "token"}, "anna", "anna.system")
	if name != "Анна Иванова" || string(picture) != "picture" {
		t.Fatalf("got %q %q", name, picture)
	}
	name, picture = a.notificationSender(liveCredentials{base: server.URL, token: "token"}, "missing", "fallback")
	if name != "fallback" || picture != nil {
		t.Fatalf("fallback: %q %q", name, picture)
	}
}
