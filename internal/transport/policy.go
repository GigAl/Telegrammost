package transport

import (
	"net/http"
	"regexp"
)

var allowedGet = regexp.MustCompile(`^(emoji|emoji/[a-zA-Z0-9]+/image|config/client|users/me|users/[a-zA-Z0-9]+/status|users/autocomplete|users/me/teams|users/[a-zA-Z0-9]+/image|users/me/teams/[a-zA-Z0-9]+/channels(/members)?|channels/[a-zA-Z0-9]+(/posts|/pinned)?|posts/[a-zA-Z0-9]+(/reactions|/thread)?|files/[a-zA-Z0-9]+(/info)?)$`)

var allowedReactionDelete = regexp.MustCompile(`^users/[a-zA-Z0-9]+/posts/[a-zA-Z0-9]+/reactions/[a-zA-Z0-9_+\-]+$`)

var PostDeletePattern = regexp.MustCompile(`^posts/[a-zA-Z0-9]+$`)

func AllowedRequest(method, path string) bool {
	if method == http.MethodGet {
		return allowedGet.MatchString(path)
	}
	if method == http.MethodDelete {
		return allowedReactionDelete.MatchString(path) || PostDeletePattern.MatchString(path)
	}
	if method == http.MethodPut {
		return profilePatch.MatchString(path) || PostEditPattern.MatchString(path)
	}
	if method == http.MethodPost {
		if postActions.MatchString(path) {
			return true
		}
		switch path {
		case "users/status/ids", "users/ids", "users/search", "channels/direct", "channels/members/me/view", "posts", "files", "reactions":
			return true
		}
	}
	return false
}

var profilePatch = regexp.MustCompile(`^users/[a-zA-Z0-9]+/patch$`)
var postActions = regexp.MustCompile(`^(posts/[a-zA-Z0-9]+/(pin|unpin)|teams/[a-zA-Z0-9]+/posts/search)$`)

var PostEditPattern = regexp.MustCompile(`^posts/[a-zA-Z0-9]+/patch$`)
