package desktop

import (
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestRestoreActivatesOnFirstRequest(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance := call(kernel32, "GetModuleHandleW", 0)
	create := func() uintptr {
		return call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x00cf0000, 50, 50, 240, 120, 0, 0, instance, 0)
	}
	frame, other := create(), create()
	if frame == 0 || other == 0 {
		t.Fatal("test windows unavailable")
	}
	defer call(user32, "DestroyWindow", frame)
	defer call(user32, "DestroyWindow", other)
	d := &desktop{frame: frame}
	pump := func() {
		end := time.Now().Add(180 * time.Millisecond)
		var msg winMessage
		for time.Now().Before(end) {
			for call(user32, "PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) != 0 {
				call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
				call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
			}
			time.Sleep(time.Millisecond)
		}
	}
	for i := 0; i < 3; i++ {
		d.hide()
		call(user32, "ShowWindow", other, 5)
		activateFrame(other)
		pump()
		d.show()
		pump()
		if call(user32, "IsWindowVisible", frame) == 0 {
			t.Fatal("first restore did not show frame")
		}
		foreground := call(user32, "GetForegroundWindow")
		if foreground != 0 && foreground != frame {
			t.Fatal("first restore did not activate frame")
		}
		if foreground == 0 {
			t.Log("interactive foreground unavailable in test desktop; visibility and retry cancellation checked")
		}
	}
	d.restoreRetries = 2
	d.restoreInputTick = lastInputTick() ^ 1
	d.retryForeground()
	if d.restoreRetries != 0 {
		t.Fatal("retry must stop after new user input")
	}
}

func TestReadingRequiresVisibleUnminimizedForegroundWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance := call(kernel32, "GetModuleHandleW", 0)
	frame := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("STATIC"))), 0, 0x00cf0000, 50, 50, 240, 120, 0, 0, instance, 0)
	if frame == 0 {
		t.Fatal("test window unavailable")
	}
	defer call(user32, "DestroyWindow", frame)
	d := &desktop{frame: frame}
	if d.IsForeground() {
		t.Fatal("initially hidden window must not permit reading")
	}
	call(user32, "ShowWindow", frame, 5)
	activateFrame(frame)
	if call(user32, "GetForegroundWindow") == frame {
		if !d.IsForeground() {
			t.Fatal("visible active window must permit reading")
		}
	} else {
		t.Log("interactive foreground unavailable; checking hidden and minimized states")
	}
	call(user32, "ShowWindow", frame, 6)
	if d.IsForeground() {
		t.Fatal("minimized window must not permit reading")
	}
	call(user32, "ShowWindow", frame, 0)
	if d.IsForeground() {
		t.Fatal("window hidden to tray must not permit reading")
	}
}
