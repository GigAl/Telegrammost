package desktop

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestSeasonalNativeIconRollover(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance := call(kernel32, "GetModuleHandleW", 0)
	name := wide("STATIC")
	frame := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 10, 10, 0, 0, instance, 0)
	if frame == 0 {
		t.Fatal("test window unavailable")
	}
	defer call(user32, "DestroyWindow", frame)
	base := call(user32, "LoadIconW", 0, 32512)
	d := &desktop{frame: frame, window: frame, baseIcon: base, appIcon: base}
	d.SetUnread(true)
	defer func() {
		if d.trayBadge != 0 {
			call(user32, "DestroyIcon", d.trayBadge)
		}
	}()
	for cycle := 0; cycle < 3; cycle++ {
		for _, date := range []string{"2026-12-15", "2027-02-19", "2027-03-04", "2027-04-28", "2027-06-01"} {
			at, _ := time.Parse("2006-01-02", date)
			d.refreshSeasonalLogo(at)
			if d.trayBadge == 0 || d.icon().Icon == d.appIcon {
				t.Fatal("seasonal rollover lost unread badge", date)
			}
			if d.logoKey != seasonalLogo(at) || d.appIcon == 0 {
				t.Fatal("native icon did not update", date)
			}
			if got := call(user32, "SendMessageW", frame, 0x7f, 1, 0); got != d.appIcon {
				t.Fatal("frame uses wrong icon", date)
			}
		}
	}
	if d.logoLarge != 0 || d.logoSmall != 0 || d.appIcon != base {
		t.Fatal("seasonal icons not released after default restore")
	}
}
