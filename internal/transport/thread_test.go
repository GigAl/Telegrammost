package transport

import "testing"

func TestThreadReadPolicy(t *testing.T) {
	if !AllowedRequest("GET", "posts/post123/thread") {
		t.Fatal("thread history must be readable")
	}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		if AllowedRequest(method, "posts/post123/thread") {
			t.Fatalf("thread endpoint must remain read-only: %s", method)
		}
	}
	for _, path := range []string{"posts/post123/thread/extra", "posts/post123/../thread", "posts/post123/threads"} {
		if AllowedRequest("GET", path) {
			t.Fatalf("unexpected endpoint allowed: %s", path)
		}
	}
}
