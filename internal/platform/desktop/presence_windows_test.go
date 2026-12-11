package desktop

import (
	"testing"
	"time"
)

func TestInputIdleWrap(t *testing.T) {
	if got := inputIdle(100, ^uint32(0)-99); got != 200*time.Millisecond {
		t.Fatalf("tick wrap: %s", got)
	}
	if got := inputIdle(300001, 1); got != 5*time.Minute {
		t.Fatal(got)
	}
}

func TestPresenceSamplesWindows(t *testing.T) {
	d := newDesktop("", "", nil)
	idle, _, err := d.Presence()
	if err != nil {
		t.Fatal(err)
	}
	if idle < 0 {
		t.Fatal("negative idle time")
	}
	d.signalPresenceChange()
	d.signalPresenceChange() // Notification bursts must not block the window loop.
	select {
	case <-d.PresenceChanges():
	default:
		t.Fatal("missing session change")
	}
}
