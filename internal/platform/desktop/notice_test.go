package desktop

import "testing"

func TestNotificationTargetRetainedUntilExactAcknowledgement(t *testing.T) {
	c := liveCredentials{base: "https://test", user: "me"}
	d := &desktop{displayedNotice: notice{identity: "https://test\nme", channel: "room1", postID: "post1"}}
	d.activateDisplayedNotice()
	first := d.pendingTarget(c)
	if first.PostID != "post1" || first.Channel != "room1" || first.ID == 0 {
		t.Fatal("exact post missing", first)
	}
	// A later incoming popup must not change the clicked destination.
	d.displayedNotice = notice{identity: "https://test\nme", channel: "room2", postID: "post2"}
	for i := 0; i < 2; i++ {
		if got := d.pendingTarget(c); got.PostID != "post1" || got.ID != first.ID {
			t.Fatal("reading consumed target", got)
		}
	}
	if got := d.pendingTarget(liveCredentials{base: c.base, user: "other"}); got.ID != 0 {
		t.Fatal("cross-account notice leaked")
	}
	d.activateDisplayedNotice()
	second := d.pendingTarget(c)
	d.acknowledgeNotice(first.ID, c)
	if d.pendingTarget(c).ID != second.ID {
		t.Fatal("stale acknowledgement lost newer click")
	}
	d.acknowledgeNotice(second.ID, c)
	if d.pendingTarget(c).ID != 0 {
		t.Fatal("ack failed")
	}
}
