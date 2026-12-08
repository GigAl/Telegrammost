package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// Saved messages use Mattermost's private flagged_post preferences. Never accept
// a user/category from the UI: all operations belong to the current account.
func (a *app) savedMessages(w http.ResponseWriter, r *http.Request) {
	c := a.credentials()
	if c.token == "" || c.user == "" {
		http.Error(w, "Сначала войдите в Mattermost", http.StatusUnauthorized)
		return
	}
	path := "users/" + url.PathEscape(c.user)
	method := http.MethodGet
	var body []byte
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("ids") == "1" {
			path += "/preferences/flagged_post"
		} else {
			page := 0
			if value := r.URL.Query().Get("page"); value != "" {
				var err error
				page, err = strconv.Atoi(value)
				if err != nil || page < 0 || page > 100000 {
					http.Error(w, "Invalid page", http.StatusBadRequest)
					return
				}
			}
			path += "/posts/flagged?page=" + strconv.Itoa(page) + "&per_page=50"
		}
	case http.MethodPut, http.MethodDelete:
		var input struct {
			PostID string `json:"post_id"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || !channelIDPattern.MatchString(input.PostID) {
			http.Error(w, "Invalid saved message", http.StatusBadRequest)
			return
		}
		preference := []map[string]string{{"user_id": c.user, "category": "flagged_post", "name": input.PostID, "value": "true"}}
		body, _ = json.Marshal(preference)
		path += "/preferences"
		method = http.MethodPut
		if r.Method == http.MethodDelete {
			path += "/delete"
			method = http.MethodPost
		}
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), method, c.base+"/api/v4/"+path, bytes.NewReader(body))
	if err != nil {
		fail(w, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.client.Do(req)
	if err != nil {
		fail(w, err)
		return
	}
	defer res.Body.Close()
	if !a.currentCredentials(c) {
		http.Error(w, "Session changed", http.StatusConflict)
		return
	}
	// Mattermost returns this specific 404 when no preference in the category
	// exists yet (including after unsaving the last post). It is an empty list,
	// not a failed account/settings request. Preserve all other server errors.
	if r.Method == http.MethodGet && r.URL.Query().Get("ids") == "1" && res.StatusCode == http.StatusNotFound {
		data, readErr := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		if readErr != nil {
			fail(w, readErr)
			return
		}
		var serverError struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(data, &serverError) == nil && serverError.ID == "api.preference.preferences_category.get.app_error" {
			writeJSON(w, []any{})
			return
		}
		res.Body = io.NopCloser(bytes.NewReader(data))
	}
	copyResponse(w, res)
}
