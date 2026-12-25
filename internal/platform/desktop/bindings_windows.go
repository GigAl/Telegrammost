package desktop

import (
	"syscall"
	bundled "telegrammost/internal/assets"
	"telegrammost/internal/domain"
	win "telegrammost/internal/platform/windows"
	"telegrammost/internal/ports"
)

type preferences = domain.Preferences
type noticeTarget = domain.NoticeTarget
type liveCredentials struct{ base, user string }
type winRect = win.Rect

var quietDurations = domain.QuietDurations
var quietLabel = domain.QuietLabel
var muted = domain.Muted
var seasonalLogo = domain.SeasonalLogo
var notificationAudioKind = domain.NotificationAudioKind
var assets = bundled.Files

// This must be a declared function: a function variable loses the compiler's
// uintptr escape contract at callers that pass Go buffers to Windows.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	return win.Call(d, name, args...)
}

var wide = win.Wide
var nativePointer = win.NativePointer
var user32 = win.User32
var shell32 = win.Shell32
var kernel32 = win.Kernel32
var ole32 = win.Ole32

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

var setAutostart = win.SetAutostart

type Desktop = desktop
type Config struct {
	Store        ports.Repository
	OpenExternal func(string)
	OnReply      func(identity, channel, postID, text string) error
	OnNotice     func()
	OnVisibility func(bool)
}

func New(address, profile string, quit func(), config Config) *Desktop {
	d := newDesktop(address, profile, quit)
	d.store = config.Store
	d.openExternal = config.OpenExternal
	d.onNotice = config.OnNotice
	d.onReply = config.OnReply
	d.onVisibility = config.OnVisibility
	return d
}
func (d *desktop) Run(show bool)                         { d.run(show) }
func (d *desktop) Command(message uint32)                { d.command(message) }
func (d *desktop) IsForeground() bool                    { return d.isForeground() }
func (d *desktop) Notify(title, body string, sound bool) { d.notify(title, body, sound) }
func (d *desktop) NotifyIncoming(title, body string, sound bool, identity, channel, postID string, avatar ...[]byte) {
	d.notifyIncoming(title, body, sound, identity, channel, postID, avatar...)
}
func (d *desktop) PendingTarget(base, user string) domain.NoticeTarget {
	return d.pendingTarget(liveCredentials{base: base, user: user})
}
func (d *desktop) AcknowledgeNotice(id uint64, base, user string) {
	d.acknowledgeNotice(id, liveCredentials{base: base, user: user})
}

var ActivateExisting = activateExisting
var SignalExisting = signalExisting

const ShowMessage = desktopShow
const HideMessage = desktopHide
const ExitMessage = desktopExit

var seasonalAsset = bundled.SeasonalAsset

type monitorInfo struct {
	Size          uint32
	Monitor, Work winRect
	Flags         uint32
}
