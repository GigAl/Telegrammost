package desktop

import (
	"fmt"
	"log"
	"strings"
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
		case 0x133, 0x138:
			return d.popupControlColor(wp, lp)
		case 0x21:
			return 1 // Activate only after an explicit click, so the reply field accepts typing.
		case 0x202:
			d.activateDisplayedNotice()
			return 0
		case 0x111:
			if wp&0xffff == 7 {
				// EN_SETFOCUS / EN_CHANGE: keep the draft open while typing.
				if wp>>16 == 0x100 || wp>>16 == 0x300 {
					call(user32, "KillTimer", d.popup, 1)
				}
				return 0
			}
			if wp>>16 != 0 {
				return 0
			}
			if wp&0xffff == 8 {
				d.sendPopupReply()
				return 0
			}
			if wp&0xffff == 3 {
				d.hidePopup()
			} else {
				d.activateDisplayedNotice()
			}
			return 0
		case 0x8108:
			d.mu.Lock()
			err := d.popupReplyError
			d.mu.Unlock()
			d.popupSending = false
			call(user32, "EnableWindow", d.popupReply, 1)
			call(user32, "EnableWindow", d.popupSend, 1)
			call(user32, "EnableWindow", d.popupClose, 1)
			if err == nil {
				call(user32, "SetWindowTextW", d.popupReply, uintptr(unsafe.Pointer(wide(""))))
				d.hidePopup()
			} else {
				call(user32, "SetWindowTextW", d.popupHint, uintptr(unsafe.Pointer(wide("Не отправлено. Повторите отправку."))))
				call(user32, "SetWindowTextW", d.popupSend, uintptr(unsafe.Pointer(wide("Отправить"))))
				call(user32, "SetFocus", d.popupReply)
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
	d.popup = call(user32, "CreateWindowExW", 0x00080088, uintptr(unsafe.Pointer(wc.Name)), uintptr(unsafe.Pointer(wide("Telegrammost — новое сообщение"))), 0x80000000, 0, 0, 0, 0, 0, 0, instance, 0)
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
	d.popupReply = call(user32, "CreateWindowExW", 0x200, uintptr(unsafe.Pointer(wide("EDIT"))), 0, 0x50810080, 0, 0, 0, 0, d.popup, 7, instance, 0)
	call(user32, "SendMessageW", d.popupReply, 0xc5, 4000, 0) // EM_SETLIMITTEXT
	call(user32, "SendMessageW", d.popupReply, 0x1501, 0, uintptr(unsafe.Pointer(wide("Ответить…"))))
	d.popupSend = child("BUTTON", "Отправить", 8)
	return true
}

func (d *desktop) showPopup(item notice, now time.Time) {
	if d.exiting || d.popupSending || (d.popup != 0 && call(user32, "IsWindowVisible", d.popup) != 0 && call(user32, "GetWindowTextLengthW", d.popupReply) > 0) || !d.createPopup() {
		return
	}
	d.mu.Lock()
	d.displayedNotice = item
	d.mu.Unlock()
	d.popupDeadline = now.Add(popupLifetime)
	call(user32, "SetWindowTextW", d.popupReply, uintptr(unsafe.Pointer(wide(""))))
	call(user32, "SetWindowTextW", d.popupHint, uintptr(unsafe.Pointer(wide("Открыть сообщение  →"))))
	call(user32, "SetWindowTextW", d.popupSend, uintptr(unsafe.Pointer(wide("Отправить"))))
	enabled := uintptr(0)
	if item.channel != "" && d.onReply != nil {
		enabled = 1
	}
	call(user32, "EnableWindow", d.popupReply, enabled)
	call(user32, "EnableWindow", d.popupSend, enabled)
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
	width, height := int32(scale(392)), int32(scale(214))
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
	place(d.popupReply, 16, 133, int32(uintptr(width)*96/dpi)-132, 32)
	place(d.popupSend, int32(uintptr(width)*96/dpi)-108, 133, 92, 32)
	place(d.popupHint, 16, 184, int32(uintptr(width)*96/dpi)-32, 18)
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
	if d.popupSending {
		return
	}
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

func (d *desktop) sendPopupReply() {
	if d.popupSending || d.onReply == nil {
		return
	}
	size := call(user32, "GetWindowTextLengthW", d.popupReply)
	buffer := make([]uint16, size+1)
	call(user32, "GetWindowTextW", d.popupReply, uintptr(unsafe.Pointer(&buffer[0])), size+1)
	text := strings.TrimSpace(syscall.UTF16ToString(buffer))
	if text == "" {
		call(user32, "SetFocus", d.popupReply)
		return
	}
	d.mu.Lock()
	item := d.displayedNotice
	d.mu.Unlock()
	if item.channel == "" {
		return
	}
	d.popupSending = true
	call(user32, "KillTimer", d.popup, 1)
	call(user32, "EnableWindow", d.popupReply, 0)
	call(user32, "EnableWindow", d.popupSend, 0)
	call(user32, "EnableWindow", d.popupClose, 0)
	call(user32, "SetWindowTextW", d.popupSend, uintptr(unsafe.Pointer(wide("Отправка…"))))
	h := d.popup
	go func() {
		err := d.onReply(item.identity, item.channel, item.postID, text)
		d.mu.Lock()
		d.popupReplyError = err
		d.mu.Unlock()
		call(user32, "PostMessageW", h, 0x8108, 0, 0)
	}()
}
