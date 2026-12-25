package desktop

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"telegrammost/internal/platform/webview"
	"telegrammost/internal/ports"
)

const desktopClass = "Telegrammost.NotificationWindow.v3"

const (
	desktopShow         = 0x8101
	wmSysCommand        = 0x0112
	systemCommandMask   = 0xfff0
	scMinimize          = 0xf020
	wmSize              = 0x0005
	sizeMinimized       = 1
	desktopHide         = 0x8102
	desktopNotify       = 0x8103
	desktopExit         = 0x8104
	trayEvent           = 0x8105
	desktopBrowserError = 0x8106
	desktopUnread       = 0x8107
)

type winPoint struct{ X, Y int32 }

type winMessage struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          winPoint
	Private        uint32
}

type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}

type notifyIcon struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

type notice struct {
	title, body       string
	sound             bool
	identity, channel string
	postID            string
	avatar            []byte
}

type desktop struct {
	presenceChanges                                            chan struct{}
	mu                                                         sync.Mutex
	window                                                     uintptr
	address, profile                                           string
	quit                                                       func()
	notices                                                    []notice
	browserErrors                                              []string
	taskbar                                                    uint32
	modernTray                                                 bool
	displayedNotice                                            notice
	pendingNotice                                              *noticeTarget
	noticeSequence                                             uint64
	openExternal                                               func(string)
	onReply                                                    func(string, string, string, string) error
	popupReply, popupSend                                      uintptr
	popupSending                                               bool
	popupReplyError                                            error
	onNotice                                                   func()
	onVisibility                                               func(bool)
	popup, popupTitle, popupBody, popupClose, popupFont        uintptr
	popupSubtitle, popupHint, popupIcon                        uintptr
	popupAvatar                                                uintptr
	popupTitleFont, popupSmallFont, popupCloseFont, popupBrush uintptr
	popupBgColor, popupTextColor, popupMutedColor              uint32
	popupRadius                                                int32
	popupCallback                                              uintptr
	popupDeadline                                              time.Time
	restoreRetries                                             int
	restoreInputTick                                           uint32
	frame                                                      uintptr
	web                                                        *webview.WebView
	appIcon                                                    uintptr
	baseIcon, logoLarge, logoSmall                             uintptr
	logoKey                                                    string
	exiting                                                    bool
	store                                                      ports.Repository
	unread                                                     bool
	trayBadge                                                  uintptr
}

func newDesktop(address, profile string, quit func()) *desktop {
	return &desktop{address: address, profile: profile, quit: quit, presenceChanges: make(chan struct{}, 1)}
}

func activateExisting() bool {
	return signalExisting(desktopShow)
}

func signalExisting(message uint32) bool {
	h := call(user32, "FindWindowW", uintptr(unsafe.Pointer(wide(desktopClass))), 0)
	if h == 0 {
		return false
	}
	if message == desktopShow {
		var process uint32
		call(user32, "GetWindowThreadProcessId", h, uintptr(unsafe.Pointer(&process)))
		if process != 0 {
			call(user32, "AllowSetForegroundWindow", uintptr(process))
		}
	}
	call(user32, "PostMessageW", h, uintptr(message), 0, 0)
	return true
}

func (d *desktop) command(msg uint32) {
	d.mu.Lock()
	h := d.window
	d.mu.Unlock()
	if h != 0 {
		call(user32, "PostMessageW", h, uintptr(msg), 0, 0)
	}
}

func (d *desktop) isForeground() bool {
	d.mu.Lock()
	frame := d.frame
	d.mu.Unlock()
	foreground := call(user32, "GetForegroundWindow")
	return frame != 0 && foreground == frame &&
		call(user32, "IsWindowVisible", frame) != 0 &&
		call(user32, "IsIconic", frame) == 0
}

func (d *desktop) notify(title, body string, sound bool) {
	d.mu.Lock()
	d.notices = append(d.notices, notice{title: title, body: body, sound: sound})
	h := d.window
	d.mu.Unlock()
	if h != 0 {
		call(user32, "PostMessageW", h, desktopNotify, 0, 0)
	}
}

func (d *desktop) notifyIncoming(title, body string, sound bool, identity, channel, postID string, avatar ...[]byte) {
	d.mu.Lock()
	var picture []byte
	if len(avatar) > 0 {
		picture = append([]byte(nil), avatar[0]...)
	}
	d.notices = append(d.notices, notice{title: title, body: body, sound: sound, identity: identity, channel: channel, postID: postID, avatar: picture})
	h := d.window
	d.mu.Unlock()
	if h != 0 {
		call(user32, "PostMessageW", h, desktopNotify, 0, 0)
	}
}

func (d *desktop) icon() notifyIcon {
	n := notifyIcon{Window: d.window, ID: 1, Flags: 1 | 2 | 4 | 0x80, Callback: trayEvent, Icon: d.appIcon}
	if d.trayBadge != 0 {
		n.Icon = d.trayBadge
	}
	n.Size = uint32(unsafe.Sizeof(n))
	tip := "Telegrammost — чат Mattermost"
	d.mu.Lock()
	unread := d.unread
	d.mu.Unlock()
	if unread {
		tip = "Telegrammost — есть непрочитанные сообщения"
	}
	copy(n.Tip[:], syscall.StringToUTF16(tip))
	return n
}

func (d *desktop) run(show bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// DPI awareness must be set before creating either the frame or WebView2.
	if proc := user32.NewProc("SetThreadDpiAwarenessContext"); proc.Find() == nil {
		proc.Call(^uintptr(3))
	}
	// OLE initializes STA COM plus the drag/drop services needed by Explorer.
	hr := call(ole32, "OleInitialize", 0)
	if failed(hr) {
		log.Printf("desktop OleInitialize failed HRESULT=0x%08x", uint32(hr))
		d.quit()
		return
	}
	defer call(ole32, "OleUninitialize")
	d.appIcon = createAppIcon(32)
	if d.appIcon == 0 {
		d.appIcon = call(user32, "LoadIconW", 0, 32512)
	}
	instance := call(kernel32, "GetModuleHandleW", 0)
	// WebView2 is created directly inside this native frame. No SetParent,
	// foreign browser window or competing DPI coordinate space is involved.
	minimizedOnTaskbar := false
	frameProc := syscall.NewCallback(func(h uintptr, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case 0x10:
			d.hide()
			return 0 // WM_CLOSE
		case wmSysCommand:
			// Панель задач и кнопка «Свернуть» передают команду до смены состояния окна.
			if wp&systemCommandMask == scMinimize && !d.minimizeToTaskbar() {
				d.hide()
				return 0
			}
		case wmSize:
			if wp == sizeMinimized {
				if !d.minimizeToTaskbar() {
					d.hide()
					return 0
				}
				d.cancelRestoreRetry()
				minimizedOnTaskbar = true
				if d.onVisibility != nil {
					d.onVisibility(false)
				}
				return 0
			}
			d.layoutBrowser()
			if minimizedOnTaskbar {
				minimizedOnTaskbar = false
				if d.onVisibility != nil {
					d.onVisibility(true)
				}
			}
			return 0
		case 0x7:
			if d.web != nil {
				d.web.Focus()
			}
			return 0
		case 0x2e0: // WM_DPICHANGED: accept Windows' suggested rectangle.
			r := (*winRect)(nativePointer(lp))
			call(user32, "SetWindowPos", h, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
			d.layoutBrowser()
			return 0
		case 0x3:
			if d.web != nil {
				d.web.PositionChanged()
			}
		}
		return call(user32, "DefWindowProcW", h, uintptr(msg), wp, lp)
	})
	d.baseIcon = d.appIcon
	frameClass := windowClass{Proc: frameProc, Instance: instance, Name: wide(desktopClass + ".Frame"), Background: 6, Cursor: call(user32, "LoadCursorW", 0, 32512), Icon: d.appIcon, SmallIcon: d.appIcon}
	frameClass.Size = uint32(unsafe.Sizeof(frameClass))
	call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&frameClass)))
	frame := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(frameClass.Name)), uintptr(unsafe.Pointer(wide("Telegrammost"))), 0x02cf0000, 0x80000000, 0x80000000, 1200, 820, 0, 0, instance, 0)
	if frame == 0 {
		log.Printf("desktop CreateWindowEx(frame) failed")
		d.quit()
		return
	}
	d.mu.Lock()
	d.frame = frame
	d.mu.Unlock()
	sizeInitialFrame(frame)
	callback := syscall.NewCallback(func(h uintptr, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case 0x2b1: // WM_WTSSESSION_CHANGE
			d.signalPresenceChange()
			return 0
		case desktopShow:
			d.show()
			return 0
		case desktopUnread:
			d.refreshTrayBadge()
			return 0
		case 0x113:
			if wp == restoreTimer {
				d.retryForeground()
			} else if wp == 1 {
				d.refreshSeasonalLogo(time.Now())
			}
			return 0
		case 0x1e:
			d.refreshSeasonalLogo(time.Now())
			return 0
		case desktopHide:
			d.hide()
			return 0
		case desktopBrowserError:
			d.mu.Lock()
			errors := d.browserErrors
			d.browserErrors = nil
			d.mu.Unlock()
			if len(errors) > 0 {
				call(user32, "MessageBoxW", d.frame, uintptr(unsafe.Pointer(wide(errors[len(errors)-1]))), uintptr(unsafe.Pointer(wide("Ошибка WebView2"))), 0x10)
			}
			return 0
		case desktopNotify:
			d.mu.Lock()
			list := d.notices
			d.notices = nil
			d.mu.Unlock()
			list = d.filterNotices(list, time.Now())
			if len(list) > 0 {
				item := list[len(list)-1]
				body := item.body
				if len(list) > 1 {
					body = fmt.Sprintf("Новых уведомлений: %d\n%s", len(list), body)
				}
				item.body = body
				d.showPopup(item, time.Now())
				if item.sound {
					go d.playNotificationSound(item.channel != "")
				}
			}
			return 0
		case trayEvent:
			event := lp & 0xffff
			if event == 0x405 {
				d.activateDisplayedNotice()
			}
			if event == 0x400 || event == 0x401 || !d.modernTray && (event == 0x202 || event == 0x203) {
				call(user32, "SetForegroundWindow", h)
				d.command(desktopShow)
			}
			if event == 0x7b || !d.modernTray && event == 0x205 {
				d.menu()
			}
			return 0
		case desktopExit:
			log.Print("desktop exit requested by command")
			d.shutdown()
			return 0
		case 0x2:
			log.Print("desktop notification window destroyed")
			d.shutdown()
			return 0
		}
		if msg == d.taskbar {
			n := d.icon()
			call(shell32, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&n)))
			d.configureTrayVersion()
			return 0
		}
		return call(user32, "DefWindowProcW", h, uintptr(msg), wp, lp)
	})
	wc := windowClass{Proc: callback, Instance: instance, Name: wide(desktopClass)}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&wc)))
	h := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(wc.Name)), uintptr(unsafe.Pointer(wide("Telegrammost"))), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if h == 0 {
		log.Printf("desktop CreateWindowEx(tray) failed")
		d.quit()
		return
	}
	d.mu.Lock()
	d.window = h
	d.mu.Unlock()
	if call(wtsapi32, "WTSRegisterSessionNotification", h, 0) == 0 {
		log.Print("session notifications unavailable; presence uses 5-second checks")
	} else {
		defer call(wtsapi32, "WTSUnRegisterSessionNotification", h)
	}
	d.taskbar = uint32(call(user32, "RegisterWindowMessageW", uintptr(unsafe.Pointer(wide("TaskbarCreated")))))
	n := d.icon()
	if call(shell32, "Shell_NotifyIconW", 0, uintptr(unsafe.Pointer(&n))) == 0 {
		log.Print("desktop tray icon creation failed")
		d.shutdown()
		return
	}
	d.configureTrayVersion()
	call(user32, "SetTimer", h, 1, 60000, 0)
	d.refreshSeasonalLogo(time.Now())
	var err error
	d.web, err = webview.Start(frame, d.address, d.profile, func(err error) {
		d.reportBrowserError(err)
	}, d.hide, d.openExternal)
	if err != nil {
		call(user32, "MessageBoxW", frame, uintptr(unsafe.Pointer(wide(err.Error()))), uintptr(unsafe.Pointer(wide("Ошибка запуска Telegrammost"))), 0x10)
		d.shutdown()
		return
	}
	if show {
		d.show()
	}
	var msg winMessage
	for {
		v := call(user32, "GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if v == 0 || int32(v) == -1 {
			break
		}
		call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
}

func (d *desktop) show() {
	log.Print("desktop restore requested")
	d.refreshSeasonalLogo(time.Now())
	d.mu.Lock()
	frame := d.frame
	d.mu.Unlock()
	if frame == 0 || d.exiting {
		return
	}
	if d.web != nil {
		d.web.Visible(true)
	}
	d.cancelRestoreRetry()
	d.restoreInputTick = lastInputTick()
	showMode := uintptr(5)
	if call(user32, "IsIconic", frame) != 0 {
		showMode = 9
	}
	call(user32, "ShowWindow", frame, showMode)
	if d.web != nil {
		d.web.Resize()
		d.web.PositionChanged()
	}
	if !activateFrame(frame) && d.window != 0 {
		d.restoreRetries = 2
		call(user32, "SetTimer", d.window, restoreTimer, 120, 0)
	}
	if d.web != nil {
		d.web.Focus()
	}
	if d.onVisibility != nil {
		d.onVisibility(true)
	}
	log.Print("desktop restored")
}

func (d *desktop) minimizeToTaskbar() bool {
	return d.store != nil && d.store.Preferences().MinimizeToTaskbar
}

func (d *desktop) hide() {
	log.Print("desktop hide requested")
	d.cancelRestoreRetry()
	d.mu.Lock()
	frame := d.frame
	d.mu.Unlock()
	if d.web != nil {
		d.web.Visible(false)
	}
	if frame != 0 {
		call(user32, "ShowWindow", frame, 0)
	}
	if d.onVisibility != nil {
		d.onVisibility(false)
	}
}

func initialWindowRect(work winRect, dpi int32) winRect {
	if dpi <= 0 {
		dpi = 96
	}
	margin := int32(20) * dpi / 96
	width, height := int32(1180)*dpi/96, int32(900)*dpi/96
	maxWidth, maxHeight := work.Right-work.Left-margin*2, work.Bottom-work.Top-margin*2
	if maxWidth < 1 {
		maxWidth = 1
	}
	if maxHeight < 1 {
		maxHeight = 1
	}
	if width > maxWidth {
		width = maxWidth
	}
	if height > maxHeight {
		height = maxHeight
	}
	x, y := work.Left+(work.Right-work.Left-width)/2, work.Top+(work.Bottom-work.Top-height)/2
	return winRect{Left: x, Top: y, Right: x + width, Bottom: y + height}
}

func sizeInitialFrame(window uintptr) {
	monitor := call(user32, "MonitorFromWindow", window, 2)
	info := monitorInfo{}
	info.Size = uint32(unsafe.Sizeof(info))
	if call(user32, "GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&info))) == 0 {
		return
	}
	dpi := int32(96)
	if p := user32.NewProc("GetDpiForWindow"); p.Find() == nil {
		v, _, _ := p.Call(window)
		if v != 0 {
			dpi = int32(v)
		}
	}
	r := initialWindowRect(info.Work, dpi)
	call(user32, "SetWindowPos", window, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14)
}

func (d *desktop) layoutBrowser() {
	if d.web != nil {
		d.web.Resize()
	}
}

func (d *desktop) shutdown() {
	log.Print("desktop shutdown requested")
	if d.exiting {
		return
	}
	d.exiting = true
	d.cancelRestoreRetry()
	d.destroyPopup()
	call(user32, "KillTimer", d.window, 1)
	n := d.icon()
	call(shell32, "Shell_NotifyIconW", 2, uintptr(unsafe.Pointer(&n)))
	if d.trayBadge != 0 {
		call(user32, "DestroyIcon", d.trayBadge)
		d.trayBadge = 0
	}
	if d.web != nil {
		d.web.Close()
	}
	if d.frame != 0 {
		call(user32, "DestroyWindow", d.frame)
	}
	if d.window != 0 {
		call(user32, "DestroyWindow", d.window)
	}
	if d.logoLarge != 0 {
		call(user32, "DestroyIcon", d.logoLarge)
		d.logoLarge = 0
	}
	if d.logoSmall != 0 {
		call(user32, "DestroyIcon", d.logoSmall)
		d.logoSmall = 0
	}
	call(user32, "PostQuitMessage", 0)
	go d.quit()
}

func (d *desktop) buildTrayMenu(now time.Time) uintptr {
	m := call(user32, "CreatePopupMenu")
	call(user32, "AppendMenuW", m, 0, 1, uintptr(unsafe.Pointer(wide("Открыть Telegrammost"))))
	call(user32, "AppendMenuW", m, 0, 2, uintptr(unsafe.Pointer(wide("Свернуть в трей"))))
	if d.store != nil {
		p := d.store.Preferences()
		appendQuietMenu(m, "Звук: "+strings.ReplaceAll(quietLabel(p.Sound, p.SoundMutedUntil, now), "ключены", "ключен"), 100, p.Sound, p.SoundMutedUntil, now)
		appendQuietMenu(m, "Уведомления: "+quietLabel(p.Notifications, p.NotificationsMutedUntil, now), 200, p.Notifications, p.NotificationsMutedUntil, now)
	}
	call(user32, "AppendMenuW", m, 0x800, 0, 0)
	call(user32, "AppendMenuW", m, 0, 3, uintptr(unsafe.Pointer(wide("Выход"))))
	return m
}

func (d *desktop) menu() {
	m := d.buildTrayMenu(time.Now())
	defer call(user32, "DestroyMenu", m)
	var p winPoint
	call(user32, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	call(user32, "SetForegroundWindow", d.window)
	selected := call(user32, "TrackPopupMenu", m, 0x100|0x2, uintptr(p.X), uintptr(p.Y), 0, d.window, 0)
	if handled, err := d.handleQuietCommand(selected, time.Now()); handled {
		if err != nil {
			call(user32, "MessageBoxW", d.frame, uintptr(unsafe.Pointer(wide(err.Error()))), uintptr(unsafe.Pointer(wide("Не удалось сохранить настройку"))), 0x10)
		}
		if err == nil && selected > 200 && selected < 206 {
			n := d.icon()
			n.Flags = 0x10
			call(shell32, "Shell_NotifyIconW", 1, uintptr(unsafe.Pointer(&n)))
		}
	} else {
		switch selected {
		case 1:
			d.show()
		case 2:
			d.command(desktopHide)
		case 3:
			log.Print("desktop exit requested from tray")
			d.shutdown()
		}
	}
	call(user32, "PostMessageW", d.window, 0, 0, 0)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

type dataBlob struct {
	Size uint32
	Data *byte
}

// Defer modal UI until the WebView2 COM callback has returned.
func (d *desktop) reportBrowserError(err error) {
	log.Printf("webview initialization error: %v", err)
	d.mu.Lock()
	d.browserErrors = append(d.browserErrors, err.Error())
	d.mu.Unlock()
	d.command(desktopBrowserError)
}
