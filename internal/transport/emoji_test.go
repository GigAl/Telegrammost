package transport

import "testing"

func TestEmojiReadOnlyPolicy(t *testing.T) {
	for _, path := range []string{"emoji", "emoji/abc123/image"} {
		if !AllowedRequest("GET", path) {
			t.Fatal("emoji read rejected", path)
		}
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if AllowedRequest(method, path) {
				t.Fatal("emoji mutation allowed", method, path)
			}
		}
	}
	for _, path := range []string{"emoji/../users/me", "emoji/abc/image/extra", "emoji/name/../../users"} {
		if AllowedRequest("GET", path) {
			t.Fatal("invalid emoji route", path)
		}
	}
	if !AllowedRequest("DELETE", "users/me/posts/post1/reactions/+1_medium_skin_tone") {
		t.Fatal("toned reaction delete rejected")
	}
}
