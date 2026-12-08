package browser

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	win "telegrammost/internal/platform/windows"
)

func TestExternalURLValidation(t *testing.T) {
	for _, link := range []string{"https://example.com/a?x=1&y=two#part", "http://127.0.0.1:8080/a", "https://example.com/a b"} {
		if _, err := externalHTTPURL(link); err != nil {
			t.Fatal(link, err)
		}
	}
	for _, link := range []string{"file:///C:/Windows/notepad.exe", "javascript:alert(1)", "https://user:password@example.com/", "mailto:a@example.com", "https://example.com/\nabc", "//example.com/", "https://"} {
		if _, err := externalHTTPURL(link); err == nil {
			t.Fatal("unsafe link accepted")
		}
	}
	if unsafe.Sizeof(win.ShellExecuteInfo{}) != 112 {
		t.Fatal("invalid Windows x64 shell structure")
	}
}
func TestBlockedBrowserDoesNotBlockEnqueueAndQueueIsBounded(t *testing.T) {
	started := make(chan struct{})
	d := newExternalLinkDispatcher(func(ctx context.Context, _ string) error {
		select {
		case <-started:
		default:
			close(started)
		}
		<-ctx.Done()
		return ctx.Err()
	}, nil)
	defer d.close()
	if err := d.enqueue("https://example.com/one"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker not started")
	}
	began := time.Now()
	for i := 0; i < 4; i++ {
		if err := d.enqueue(fmt.Sprintf("https://example.com/%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.enqueue("https://example.com/full"); err == nil {
		t.Fatal("unbounded launch queue")
	}
	if time.Since(began) > time.Second {
		t.Fatal("blocked browser blocked caller")
	}
}
func TestExternalLinkTimeoutAllowsNextRequest(t *testing.T) {
	results := make(chan error, 2)
	var calls atomic.Int32
	d := newExternalLinkDispatcher(func(ctx context.Context, _ string) error {
		if calls.Add(1) == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}, func(err error) { results <- err })
	d.timeout = 25 * time.Millisecond
	defer d.close()
	d.enqueue("https://example.com/one")
	d.enqueue("https://example.com/two")
	select {
	case err := <-results:
		if err == nil {
			t.Fatal("timeout missing")
		}
	case <-time.After(time.Second):
		t.Fatal("timed-out browser never reported")
	}
	select {
	case err := <-results:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("next link did not run")
	}
}
