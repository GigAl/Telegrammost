package desktop

import (
	"errors"
	"testing"
	"time"
)

func TestBrowserErrorCallbackOnlyQueuesUI(t *testing.T) {
	d := newDesktop("", "", func() {})
	done := make(chan struct{})
	go func() { d.reportBrowserError(errors.New("test")); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WebView callback blocked on modal UI")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.browserErrors) != 1 || d.browserErrors[0] != "test" {
		t.Fatal("error was not queued")
	}
}
