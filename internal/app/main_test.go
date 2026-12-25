package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLoginAndProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sub/api/v4/users/login":
			var data map[string]string
			if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
				t.Error(err)
			}
			if data["password"] != "secret" || data["token"] != "123456" {
				t.Error("credentials or MFA missing")
			}
			w.Header().Set("Token", "test-token")
			writeJSON(w, map[string]string{"id": "me"})
		case "/sub/api/v4/users/me":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				w.WriteHeader(401)
				return
			}
			writeJSON(w, map[string]string{"id": "me"})
		case "/sub/api/v4/posts":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				t.Error("missing upstream authorization")
			}
			if r.Method != "POST" {
				t.Error("method lost")
			}
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "hello") {
				t.Error("body lost")
			}
			w.WriteHeader(201)
			_, _ = w.Write(body)
		case "/sub/api/v4/files/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte{0, 1, 2, 255})
		default:
			t.Error("unexpected upstream path", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()
	a := &app{client: upstream.Client()}
	body := `{"server":"` + upstream.URL + `/sub/","login":"alice","password":"secret","mfa":"123456"}`
	w := httptest.NewRecorder()
	a.login(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(body)))
	if w.Code != 200 || a.token != "test-token" {
		t.Fatalf("login failed: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("POST", "/api/mm/posts", strings.NewReader(`{"message":"hello"}`)))
	if w.Code != 201 {
		t.Fatalf("proxy failed: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("GET", "/api/mm/files/file", nil))
	if w.Code != 200 || len(w.Body.Bytes()) != 4 || w.Body.Bytes()[3] != 255 {
		t.Fatal("binary download corrupted")
	}
}

func TestGuard(t *testing.T) {
	a := &app{host: "127.0.0.1:1234", secret: "key"}
	h := a.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		host, key, origin string
		status            int
	}{{"127.0.0.1:1234", "key", "http://127.0.0.1:1234", 204}, {"evil.example", "key", "", 403}, {"127.0.0.1:1234", "", "", 403}, {"127.0.0.1:1234", "key", "https://evil.example", 403}} {
		r := httptest.NewRequest("POST", "http://"+tc.host+"/api/login", nil)
		r.Header.Set("X-App-Key", tc.key)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("guard: got %d, want %d", w.Code, tc.status)
		}
	}
}

func TestFailedLoginDoesNotSaveToken(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer s.Close()
	a := &app{client: s.Client()}
	w := httptest.NewRecorder()
	a.login(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"server":"`+s.URL+`","token":"bad"}`)))
	if w.Code != 401 || a.token != "" {
		t.Fatal("invalid token accepted")
	}
}

func TestRemotePlaintextLoginRejected(t *testing.T) {
	a := &app{client: &http.Client{}}
	w := httptest.NewRecorder()
	a.login(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"server":"http://192.0.2.1","token":"secret"}`)))
	if w.Code != 400 || a.token != "" {
		t.Fatal("remote HTTP credentials must be rejected before any request")
	}
}

func TestProxyRestrictsOperations(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		allowed      bool
	}{
		{"GET", "channels/abc123/posts", true},
		{"GET", "files/abc123/info", true},
		{"POST", "posts", true},
		{"POST", "users/ids", true},
		{"POST", "users/me/password", false},
		{"POST", "users/me/tokens", false},
		{"GET", "config", false},
		{"GET", "files/../config", false},
		{"GET", "files/abc?redirect=evil", false},
		{"DELETE", "posts/abc123", true},
	} {
		if allowedMattermostRequest(tc.method, tc.path) != tc.allowed {
			t.Errorf("unexpected permission: %s %s", tc.method, tc.path)
		}
	}
}

func TestProxyDoesNotFollowRedirect(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked = true }))
	defer other.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 302) }))
	defer upstream.Close()
	a := &app{base: upstream.URL, token: "secret", client: &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}}
	w := httptest.NewRecorder()
	a.proxy(w, httptest.NewRequest("GET", "/api/mm/posts/abc123", nil))
	if w.Code != 302 || leaked {
		t.Fatal("upstream redirect must not forward credentials")
	}
}

// Для скачивания действует таймаут передачи файлов, а WebView получает исходный размер.
func TestProxy_DownloadPreservesFileLength(t *testing.T) {
	// Arrange
	const content = "test data only"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=test.exe")
		_, _ = io.WriteString(w, content)
	}))
	defer server.Close()
	ordinary := server.Client()
	ordinary.Timeout = time.Nanosecond
	a := &app{base: server.URL, token: "test-token", client: ordinary, uploadClient: &http.Client{}}
	w := httptest.NewRecorder()

	// Act
	a.proxy(w, httptest.NewRequest(http.MethodGet, "/api/mm/files/file", nil))

	// Assert
	if w.Code != http.StatusOK || w.Body.String() != content ||
		w.Header().Get("Content-Length") != strconv.Itoa(len(content)) {
		t.Fatalf("Не удалось получить вложение целиком: %d %v", w.Code, w.Header())
	}
	if w.Header().Get("Content-Disposition") != "attachment; filename=test.exe" {
		t.Fatal("Потеряно имя файла")
	}
}
