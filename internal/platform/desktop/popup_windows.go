package desktop

import (
	"fmt"
	"log"
	"syscall"
	"time"
	"unsafe"
)

const popupLifetime = 20 * time.Second

func (d *desktop) pendingTarget(c liveCredentials) noticeTarget {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pendingNotice == nil || c.user == "" || d.pendingNotice.Identity != c.base+"\n"+c.user {
		return noticeTarget{}
	}
	return *d.pendingNotice
}

func (d *desktop) acknowledgeNotice(id uint64, c liveCredentials) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pendingNotice != nil && d.pendingNotice.ID == id && d.pendingNotice.Identity == c.base+"\n"+c.user {
		d.pendingNotice = nil
	}
}

func (d *desktop) activateDisplayedNotice() {
	d.mu.Lock()
	item := d.displayedNotice
	if item.channel != "" {
		d.noticeSequence++
		d.pendingNotice = &noticeTarget{ID: d.noticeSequence, Channel: item.channel, PostID: item.postID, Identity: item.identity}
	}
	d.mu.Unlock()
	d.hidePopup()
	d.show()
	if d.onNotice != nil {
		d.onNotice()
	}
	log.Print("notification clicked; restore requested")
}

func (d *desktop) createPopup() bool {
	if d.popup != 0 {
		return true
	}
	instance := call(kernel32, "GetModuleHandleW", 0)
	d.popupCallback = syscall.NewCallback(func(h uintptr, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case 0xf:
			d.paintPopup(h)
			return 0
		case 0x14:
			return 1
		case 0x138:
			return d.popupControlColor(wp, lp)
		case 0x21:
			return 3 // MA_NOACTIVATE: notifications never steal keyboard focus.
		case 0x202:
			d.activateDisplayedNotice()
			return 0
		case 0x111:
			if wp&0xffff == 3 {
				d.hidePopup()
			} else {
				d.activateDisplayedNotice()
			}
			return 0
		case 0x113:
			remaining := time.Until(d.popupDeadline)
			if remaining <= 0 {
				d.hidePopup()
			} else {
				call(user32, "SetTimer", d.popup, 1, uintptr(remaining/time.Millisecond+1), 0)
			}
			return 0
		case 0x10:
			d.hidePopup()
			return 0
		}
		return call(user32, "DefWindowProcW", h, uintptr(msg), wp, lp)
	})
	wc := windowClass{Proc: d.popupCallback, Instance: instance, Name: wide(fmt.Sprintf("%s.Notification.%p", desktopClass, d)), Style: 0x20000, Background: 0, Cursor: call(user32, "LoadCursorW", 0, 32512)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&wc)))
	d.popup = call(user32, "CreateWindowExW", 0x08080088, uintptr(unsafe.Pointer(wc.Name)), uintptr(unsafe.Pointer(wide("Telegrammost — новое сообщение"))), 0x80000000, 0, 0, 0, 0, 0, 0, instance, 0)
	if d.popup == 0 {
		log.Print("notification popup creation failed")
		return false
	}
	child := func(class, text string, id uintptr) uintptr {
		style := uintptr(0x50000100)
		if id == 3 {
			style = 0x50000301
		}
		if id == 6 {
			style = 0x50000103
		}
		return call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), style, 0, 0, 0, 0, d.popup, id, instance, 0)
	}
	d.popupTitle = child("STATIC", "", 1)
	d.popupBody = child("STATIC", "", 2)
	d.popupClose = child("STATIC", "×", 3)
	d.popupSubtitle = child("STATIC", "", 4)
	d.popupHint = child("STATIC", "Открыть сообщение  →", 5)
	d.popupIcon = child("STATIC", "", 6)
	return true
}

func (d *desktop) showPopup(item notice, now time.Time) {
	if d.exiting || !d.createPopup() {
		return
	}
	d.mu.Lock()
	d.displayedNotice = item
	d.mu.Unlock()
	d.popupDeadline = now.Add(popupLifetime)
	call(user32, "SetWindowTextW", d.popupTitle, uintptr(unsafe.Pointer(wide("Telegrammost"))))
	call(user32, "SetWindowTextW", d.popupSubtitle, uintptr(unsafe.Pointer(wide(truncateRunes(item.title, 75)))))
	oldAvatar := d.popupAvatar
	d.popupAvatar = avatarIcon(item.avatar, 32)
	icon := d.popupAvatar
	if icon == 0 {
		icon = d.appIcon
	}
	call(user32, "SendMessageW", d.popupIcon, 0x170, icon, 0)
	if oldAvatar != 0 {
		call(user32, "DestroyIcon", oldAvatar)
	}
	call(user32, "SetWindowTextW", d.popupBody, uintptr(unsafe.Pointer(wide(truncateRunes(item.body, 170)))))
	monitor := call(user32, "MonitorFromWindow", d.frame, 2)
	info := monitorInfo{}
	info.Size = uint32(unsafe.Sizeof(info))
	call(user32, "GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&info)))
	dpi := uintptr(96)
	if proc := user32.NewProc("GetDpiForWindow"); proc.Find() == nil {
		if value, _, _ := proc.Call(d.frame); value > 0 {
			dpi = value
		}
	}
	scale := func(n int32) uintptr { return uintptr(n * int32(dpi) / 96) }
	width, height := int32(scale(392)), int32(scale(164))
	if width > info.Work.Right-info.Work.Left-16 {
		width = info.Work.Right - info.Work.Left - 16
	}
	x, y := info.Work.Right-width-int32(scale(12)), info.Work.Bottom-height-int32(scale(12))
	d.stylePopup(dpi, width, height)
	place := func(control uintptr, x, y, w, h int32) {
		call(user32, "SetWindowPos", control, 0, scale(x), scale(y), scale(w), scale(h), 0x14)
	}
	place(d.popupIcon, 16, 14, 32, 32)
	place(d.popupTitle, 56, 14, int32(uintptr(width)*96/dpi)-104, 20)
	place(d.popupSubtitle, 56, 35, int32(uintptr(width)*96/dpi)-104, 18)
	place(d.popupBody, 16, 65, int32(uintptr(width)*96/dpi)-32, 60)
	place(d.popupHint, 16, 139, int32(uintptr(width)*96/dpi)-32, 18)
	place(d.popupClose, int32(uintptr(width)*96/dpi)-40, 10, 26, 26)
	call(user32, "SetWindowPos", d.popup, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x50)
	call(user32, "ShowWindow", d.popup, 4)
	if visibleAt := time.Now(); visibleAt.After(now) {
		d.popupDeadline = visibleAt.Add(popupLifetime)
	}
	call(user32, "SetTimer", d.popup, 1, uintptr(popupLifetime/time.Millisecond), 0)
	log.Print("notification popup shown duration=20s")
}

func (d *desktop) hidePopup() {
	if d.popup != 0 {
		call(user32, "KillTimer", d.popup, 1)
		call(user32, "ShowWindow", d.popup, 0)
	}
}

func (d *desktop) destroyPopup() {
	d.hidePopup()
	if d.popup != 0 {
		call(user32, "DestroyWindow", d.popup)
		d.popup = 0
	}
	if d.popupAvatar != 0 {
		call(user32, "DestroyIcon", d.popupAvatar)
		d.popupAvatar = 0
	}
	d.freePopupStyle()
}
