package updates

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type clientFunc func(*http.Request) (*http.Response, error)

func (f clientFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func releaseJSON(tag, assetURL string) string {
	data := map[string]any{"tag_name": tag, "assets": []map[string]string{{
		"name": "Telegrammost-" + tag + "-windows-x64.zip", "state": "uploaded", "browser_download_url": assetURL,
	}}}
	b, _ := json.Marshal(data)
	return string(b)
}

func TestVersionOrdering(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"v1.10.0", "1.9.9", 1}, {"v1.2.3", "1.2.3", 0},
		{"1.2.3-beta.2", "1.2.3-beta.10", -1}, {"1.2.3", "1.2.3-rc.1", 1},
		{"1.2.3+build.2", "1.2.3+build.1", 0}, {"1.2.3-alpha", "1.2.3-alpha.1", -1},
		{"1.2.3-1", "1.2.3-alpha", -1}, {"999999999999999999999.0.0", "2.0.0", 1},
	} {
		t.Run(tt.a+"/"+tt.b, func(t *testing.T) {
			a, err := parseVersion(tt.a)
			if err != nil {
				t.Fatal(err)
			}
			b, err := parseVersion(tt.b)
			if err != nil {
				t.Fatal(err)
			}
			if got := compare(a, b); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
	for _, s := range []string{"dev", "v1.2", "v01.2.3", "1.2.3-beta.01", "1.2.3<script>", "1.2.3-"} {
		if _, err := parseVersion(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestCheckRelease(t *testing.T) {
	const download = repositoryURL + "/releases/download/v1.10.0/Telegrammost-v1.10.0-windows-x64.zip"
	for _, tt := range []struct {
		name, current, body, status, download string
		code                                  int
		wantErr                               bool
	}{
		{"new version", "v1.9.0", releaseJSON("v1.10.0", download), "available", download, 200, false},
		{"equal", "v1.10.0", releaseJSON("v1.10.0", download), "up_to_date", "", 200, false},
		{"no downgrade", "v2.0.0", releaseJSON("v1.10.0", download), "up_to_date", "", 200, false},
		{"local build", "dev", releaseJSON("v1.10.0", download), "development", download, 200, false},
		{"stable over beta", "v1.10.0-beta.1", releaseJSON("v1.10.0", download), "available", download, 200, false},
		{"no releases", "v1.0.0", "{}", "no_release", "", 404, false},
		{"no binary", "v1.0.0", `{"tag_name":"v1.10.0"}`, "no_binary", "", 200, false},
		{"wrong download origin", "v1.0.0", releaseJSON("v1.10.0", "https://evil.example/app.zip"), "no_binary", "", 200, false},
		{"wrong tag asset", "v1.0.0", releaseJSON("v1.10.0", repositoryURL+"/releases/download/v1.0.0/Telegrammost-v1.0.0-windows-x64.zip"), "no_binary", "", 200, false},
		{"prerelease", "v1.0.0", `{"tag_name":"v2.0.0","prerelease":true}`, "", "", 200, true},
		{"draft", "v1.0.0", `{"tag_name":"v2.0.0","draft":true}`, "", "", 200, true},
		{"beta tag", "v1.0.0", `{"tag_name":"v2.0.0-beta.1"}`, "", "", 200, true},
		{"invalid tag", "v1.0.0", `{"tag_name":"latest"}`, "", "", 200, true},
		{"bad JSON", "v1.0.0", "<html>bad gateway</html>", "", "", 200, true},
		{"oversized", "v1.0.0", strings.Repeat(" ", (1<<20)+1), "", "", 200, true},
		{"rate limited", "v1.0.0", "{}", "", "", 429, true},
		{"forbidden", "v1.0.0", "{}", "", "", 403, true},
		{"server error", "v1.0.0", "{}", "", "", 503, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := New(clientFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != latestURL || r.Method != http.MethodGet {
					t.Fatal("wrong request", r)
				}
				if r.Header.Get("Authorization") != "" || r.Header.Get("X-App-Key") != "" || r.Header.Get("Cookie") != "" {
					t.Fatal("credentials leaked")
				}
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > 10*time.Second {
					t.Fatal("missing timeout")
				}
				if r.Header.Get("User-Agent") == "" {
					t.Fatal("missing GitHub user agent")
				}
				return &http.Response{StatusCode: tt.code, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			}), tt.current)
			got, err := c.Check(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.wantErr && (got.Status != tt.status || got.DownloadURL != tt.download || got.CurrentVersion != tt.current) {
				t.Fatalf("result: %+v", got)
			}
			_, _ = c.Check(context.Background())
			if calls != 1 {
				t.Fatal("repeated clicks bypassed cache")
			}
		})
	}
}

func TestNetworkFailureDoesNotExposeDetails(t *testing.T) {
	c := New(clientFunc(func(*http.Request) (*http.Response, error) { return nil, fmt.Errorf("private proxy detail") }), "v1.0.0")
	_, err := c.Check(context.Background())
	if err == nil || strings.Contains(err.Error(), "private proxy detail") {
		t.Fatal(err)
	}
}
