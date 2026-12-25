package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func (a *app) proxy(w http.ResponseWriter, r *http.Request) {
	a.mu.RLock()
	base, token, user := a.base, a.token, a.userID
	a.mu.RUnlock()
	if token == "" {
		http.Error(w, "Сначала войдите в Mattermost", 401)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/mm/")
	// Keep authenticated requests inside Mattermost API v4.
	for _, s := range strings.Split(path, "/") {
		if s == ".." || s == "." || strings.ContainsAny(s, "\\%") {
			http.Error(w, "Invalid path", 400)
			return
		}
	}
	if r.Method != "GET" && r.Method != "POST" && r.Method != "DELETE" && r.Method != "PUT" {
		http.Error(w, "Method not allowed", 405)
		return
	}
	if !allowedMattermostRequest(r.Method, path) {
		http.Error(w, "API operation is not supported by this client", 403)
		return
	}
	if r.Method == http.MethodDelete && allowedPostDelete.MatchString(path) {
		c := a.credentials()
		if c.base != base || c.token != token {
			http.Error(w, "Session changed", 403)
			return
		}
		var message mmPost
		if err := a.fetchMM(r.Context(), base, token, path, &message); err != nil {
			fail(w, err)
			return
		}
		if message.UserID != c.user || !a.currentCredentials(c) {
			http.Error(w, "Only your own messages can be deleted", 403)
			return
		}
	}
	if r.Method == http.MethodPut && allowedPostEdit.MatchString(path) {
		c := a.credentials()
		var message mmPost
		if c.base != base || c.token != token {
			http.Error(w, "Session changed", 403)
			return
		}
		if err := a.fetchMM(r.Context(), base, token, strings.TrimSuffix(path, "/patch"), &message); err != nil {
			fail(w, err)
			return
		}
		if message.UserID != c.user || message.Type != "" || message.Deleted != 0 || !a.currentCredentials(c) {
			http.Error(w, "Only your own messages can be edited", 403)
			return
		}
		var patch struct {
			Message string `json:"message"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&patch) != nil || strings.TrimSpace(patch.Message) == "" {
			http.Error(w, "Invalid message", 400)
			return
		}
		body, _ := json.Marshal(patch)
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	if r.Method == http.MethodPut && !allowedPostEdit.MatchString(path) {
		a.mu.RLock()
		ownProfile := path == "users/"+a.userID+"/patch"
		a.mu.RUnlock()
		if !ownProfile {
			http.Error(w, "Only your own profile can be edited", 403)
			return
		}
		var profile struct {
			First    string `json:"first_name"`
			Last     string `json:"last_name"`
			Nickname string `json:"nickname"`
			Position string `json:"position"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&profile) != nil {
			http.Error(w, "Invalid profile fields", 400)
			return
		}
		body, _ := json.Marshal(profile)
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	// A hidden WebView can retain DOM focus; native foreground is authoritative.
	if path == "channels/members/me/view" && a.desktop != nil && !a.desktop.IsForeground() {
		writeJSON(w, map[string]bool{"marked": false})
		return
	}
	cacheKey := ""
	if a.mediaDisk != nil && user != "" && r.Method == http.MethodGet && cachedAttachmentPath.MatchString(path) {
		cacheKey = a.mediaDisk.key(base, user, path)
		if a.mediaDisk.serve(w, r, cacheKey) {
			return
		}
	}
	endpoint := base + "/api/v4/" + path
	if r.URL.RawQuery != "" {
		endpoint += "?" + r.URL.RawQuery
	}
	limit := int64(50 << 20)
	upload := r.Method == http.MethodPost && path == "files"
	if upload {
		limit = (2 << 30) + (1 << 20)
	}
	if r.ContentLength > limit {
		http.Error(w, "Размер запроса превышает лимит клиента", http.StatusRequestEntityTooLarge)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, endpoint, http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		fail(w, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if r.ContentLength >= 0 {
		req.ContentLength = r.ContentLength
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	// Stream the body directly; do not buffer large attachments in Go memory.
	client := a.client
	download := r.Method == http.MethodGet && strings.HasPrefix(path, "files/") && !strings.HasSuffix(path, "/info")
	if (upload || download) && a.uploadClient != nil {
		client = a.uploadClient
	}
	res, err := client.Do(req)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "Размер запроса превышает лимит клиента", http.StatusRequestEntityTooLarge)
			return
		}
		fail(w, err)
		return
	}
	defer res.Body.Close()
	if path == "channels/members/me/view" && res.StatusCode >= 200 && res.StatusCode < 300 {
		a.requestUnreadRefresh()
	}
	if download && res.StatusCode == http.StatusOK && res.ContentLength >= 0 {
		// WebView распознаёт обрыв передачи по несовпадению длины ответа.
		w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
	if cacheKey != "" {
		a.mediaDisk.copy(w, res, cacheKey, path)
	} else {
		copyResponse(w, res)
	}
}

func copyResponse(w http.ResponseWriter, res *http.Response) {
	for _, h := range []string{"Content-Type", "Content-Disposition"} {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = io.Copy(w, res.Body)
}
