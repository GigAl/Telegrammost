// Package updates checks public Telegrammost releases without account credentials.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const latestURL = "https://api.github.com/repos/GigAl/Telegrammost/releases/latest"
const repositoryURL = "https://github.com/GigAl/Telegrammost"

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

type Result struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version,omitempty"`
	Status         string `json:"status"`
	DownloadURL    string `json:"download_url,omitempty"`
	ReleaseURL     string `json:"release_url,omitempty"`
}

type Checker struct {
	client  HTTPClient
	version string
	mu      sync.Mutex
	checked time.Time
	result  Result
	err     error
}

func New(client HTTPClient, currentVersion string) *Checker {
	return &Checker{client: client, version: currentVersion}
}

// Check coalesces repeated clicks, including failures, for one minute.
func (c *Checker) Check(ctx context.Context) (Result, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.checked.IsZero() && time.Since(c.checked) < time.Minute {
		return c.result, c.err
	}
	result, err := c.fetch(ctx)
	if ctx.Err() == nil {
		c.result, c.err, c.checked = result, err, time.Now()
	}
	return result, err
}

func (c *Checker) fetch(parent context.Context) (Result, error) {
	result := Result{CurrentVersion: c.version}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Telegrammost-update-check")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := c.client.Do(req)
	if err != nil {
		return result, errors.New("Не удалось связаться с GitHub. Проверьте подключение к интернету и повторите позже.")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound:
		result.Status = "no_release"
		return result, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		return result, errors.New("GitHub временно ограничил запросы. Повторите проверку позже.")
	case http.StatusOK:
	default:
		return result, fmt.Errorf("GitHub недоступен (HTTP %d). Повторите проверку позже.", res.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name  string `json:"name"`
			State string `json:"state"`
			URL   string `json:"browser_download_url"`
		} `json:"assets"`
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 || json.Unmarshal(body, &release) != nil {
		return result, errors.New("Не удалось прочитать данные релиза GitHub. Повторите проверку позже.")
	}
	latest, err := parseVersion(release.Tag)
	if err != nil || release.Draft || release.Prerelease || len(latest.pre) != 0 {
		return result, errors.New("GitHub вернул некорректный стабильный релиз.")
	}
	result.LatestVersion = release.Tag
	result.ReleaseURL = repositoryURL + "/releases/tag/" + url.PathEscape(release.Tag)
	assetName := "Telegrammost-" + release.Tag + "-windows-x64.zip"
	expectedURL := repositoryURL + "/releases/download/" + url.PathEscape(release.Tag) + "/" + assetName
	for _, asset := range release.Assets {
		if asset.Name == assetName && asset.State == "uploaded" && asset.URL == expectedURL {
			result.DownloadURL = expectedURL
			break
		}
	}
	current, err := parseVersion(c.version)
	switch {
	case err != nil:
		result.Status = "development"
	case compare(latest, current) <= 0:
		result.Status = "up_to_date"
		result.DownloadURL = ""
	case result.DownloadURL == "":
		result.Status = "no_binary"
	default:
		result.Status = "available"
	}
	return result, nil
}
