package desktop

import (
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestNativePopupLifetimeAndClick(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance := call(kernel32, "GetModuleHandleW", 0)
	frame := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0, 0, 0, 10, 10, 0, 0, instance, 0)
	if frame == 0 {
		t.Fatal("test frame unavailable")
	}
	defer call(user32, "DestroyWindow", frame)
	d := &desktop{frame: frame}
	defer d.destroyPopup()
	item := notice{title: "Telegrammost test", body: "Notification lifecycle test", channel: "room", postID: "post", identity: "server\nme"}
	now := time.Now()
	d.showPopup(item, now)
	if d.popup == 0 || d.popupDeadline.Before(now.Add(20*time.Second)) {
		t.Fatal("popup duration not 20 seconds")
	}
	if call(user32, "IsWindowVisible", d.popup) == 0 {
		t.Fatal("popup not shown")
	}
	call(user32, "SendMessageW", d.popup, 0x113, 1, 0)
	if call(user32, "IsWindowVisible", d.popup) == 0 {
		t.Fatal("early timer hid popup")
	}
	d.popupDeadline = time.Now().Add(-time.Second)
	call(user32, "SendMessageW", d.popup, 0x113, 1, 0)
	if call(user32, "IsWindowVisible", d.popup) != 0 {
		t.Fatal("expired popup remained visible")
	}
	d.showPopup(item, time.Now())
	call(user32, "SendMessageW", d.popup, 0x111, 2, 0) // click on the body static control
	target := d.pendingTarget(liveCredentials{base: "server", user: "me"})
	if target.PostID != "post" || call(user32, "IsWindowVisible", frame) == 0 || call(user32, "IsWindowVisible", d.popup) != 0 {
		t.Fatal("popup click failed to restore/retain exact target", target)
	}
}

func TestNativePopupActualTwentySeconds(t *testing.T) {
	if os.Getenv("TELEGRAMMOST_POPUP_TIMING_TEST") != "1" {
		t.Skip("explicit wall-clock popup check")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desktop{}
	defer d.destroyPopup()
	d.showPopup(notice{title: "Telegrammost timing test", body: "Проверка автоматического закрытия через 20 секунд"}, time.Now())
	if d.popup == 0 {
		t.Fatal("popup unavailable")
	}
	started := d.popupDeadline.Add(-popupLifetime)
	var msg winMessage
	for time.Since(started) < 23*time.Second {
		for call(user32, "PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) != 0 {
			call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
			call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
		}
		if call(user32, "IsWindowVisible", d.popup) == 0 {
			if time.Since(started) < 20*time.Second {
				t.Fatal("popup disappeared early", time.Since(started))
			}
			t.Log("native popup expired after", time.Since(started))
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("native popup did not expire")
}
