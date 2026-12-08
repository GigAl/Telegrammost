package desktop

import (
	"log"
	"unsafe"
)

const restoreTimer = 3

func (d *desktop) configureTrayVersion() {
	n := d.icon()
	n.Timeout = 4 // NOTIFYICON_VERSION_4; union member uVersion.
	d.modernTray = call(shell32, "Shell_NotifyIconW", 4, uintptr(unsafe.Pointer(&n))) != 0
}

func lastInputTick() uint32 {
	info := struct{ Size, Tick uint32 }{Size: 8}
	call(user32, "GetLastInputInfo", uintptr(unsafe.Pointer(&info)))
	return info.Tick
}

func activateFrame(frame uintptr) bool {
	call(user32, "SetForegroundWindow", frame)
	call(user32, "BringWindowToTop", frame)
	call(user32, "SetActiveWindow", frame)
	call(user32, "SetFocus", frame)
	return call(user32, "GetForegroundWindow") == frame
}

func (d *desktop) cancelRestoreRetry() {
	d.restoreRetries = 0
	if d.window != 0 {
		call(user32, "KillTimer", d.window, restoreTimer)
	}
}

func (d *desktop) retryForeground() {
	d.cancelRestoreTimerOnly()
	if d.exiting || d.restoreRetries == 0 || d.frame == 0 || call(user32, "IsWindowVisible", d.frame) == 0 {
		d.restoreRetries = 0
		return
	}
	// Never steal focus back after a newer click/key press in another application.
	if lastInputTick() != d.restoreInputTick {
		d.restoreRetries = 0
		return
	}
	d.restoreRetries--
	if activateFrame(d.frame) {
		d.restoreRetries = 0
		if d.web != nil {
			d.web.Focus()
		}
		return
	}
	if d.restoreRetries > 0 {
		call(user32, "SetTimer", d.window, restoreTimer, 120, 0)
	} else {
		log.Print("foreground activation was denied by Windows")
	}
}

func (d *desktop) cancelRestoreTimerOnly() {
	if d.window != 0 {
		call(user32, "KillTimer", d.window, restoreTimer)
	}
}
