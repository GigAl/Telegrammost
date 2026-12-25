package desktop

import (
	"fmt"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestPopupQuickReplyKeepsDraftAndRetries(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	calls := 0
	d := &desktop{onReply: func(identity, channel, post, text string) error {
		calls++
		if identity != "server\nme" || channel != "room" || post != "post" || text != "Ответ" {
			return fmt.Errorf("incorrect target")
		}
		if calls == 1 {
			return fmt.Errorf("offline")
		}
		return nil
	}}
	defer d.destroyPopup()
	d.showPopup(notice{identity: "server\nme", channel: "room", postID: "post"}, time.Now())
	call(user32, "SetWindowTextW", d.popupReply, uintptr(unsafe.Pointer(wide("Ответ"))))
	d.showPopup(notice{channel: "other"}, time.Now())
	if d.displayedNotice.channel != "room" {
		t.Fatal("draft replaced")
	}
	for attempt := 0; attempt < 2; attempt++ {
		d.sendPopupReply()
		d.sendPopupReply()
		deadline := time.Now().Add(3 * time.Second)
		for d.popupSending && time.Now().Before(deadline) {
			var msg winMessage
			for call(user32, "PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) != 0 {
				call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
				call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
			}
			time.Sleep(time.Millisecond)
		}
		if d.popupSending {
			t.Fatal("reply stuck")
		}
		if attempt == 0 && (call(user32, "GetWindowTextLengthW", d.popupReply) == 0 || call(user32, "IsWindowVisible", d.popup) == 0) {
			t.Fatal("failed reply lost")
		}
	}
	if calls != 2 || call(user32, "IsWindowVisible", d.popup) != 0 {
		t.Fatal("reply failed", calls)
	}
}
