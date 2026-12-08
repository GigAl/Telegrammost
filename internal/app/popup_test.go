package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHiddenNativeWindowNeverMarksMessagesRead(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.Write([]byte(`{"status":"OK"}`)) }))
	defer server.Close()
	a := &app{base: server.URL, token: "test-token", userID: "me", client: server.Client(), desktop: &desktop{}}
	w := httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("POST", "/api/mm/channels/members/me/view", strings.NewReader(`{"channel_id":"room"}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"marked":false`) || calls != 0 {
		t.Fatal("hidden WebView marked message read", w.Code, w.Body.String(), calls)
	}
}
