package app

import (
	"syscall"
	bundled "telegrammost/internal/assets"
	"telegrammost/internal/domain"
	native "telegrammost/internal/platform/desktop"
	win "telegrammost/internal/platform/windows"
	"telegrammost/internal/state"
	"telegrammost/internal/transport"
)

type preferences = domain.Preferences
type savedSession = domain.SavedSession
type uiState = domain.UIState
type chatListPreferences = domain.ChatListPreferences
type mmPost = domain.Post
type mmChannel = domain.Channel
type storage = state.Repository

func newStorage(dir string) *storage { return state.New(dir, win.Protector{}) }

var channelIDPattern = domain.ChannelIDPattern
var validUIState = domain.ValidUIState
var quietDurations = domain.QuietDurations
var muted = domain.Muted
var quietLabel = domain.QuietLabel
var seasonalLogo = domain.SeasonalLogo
var notificationAudioKind = domain.NotificationAudioKind
var validateAudio = domain.ValidateAudio

const maxAudioBytes = domain.MaxAudioBytes

var assets = bundled.Files
var wide = win.Wide

//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	return win.Call(d, name, args...)
}

var protectData = win.ProtectData
var unprotectData = win.UnprotectData
var setAutostart = win.SetAutostart
var nativePointer = win.NativePointer

var activateExisting = native.ActivateExisting
var signalExisting = native.SignalExisting

const desktopShow = native.ShowMessage
const desktopHide = native.HideMessage
const desktopExit = native.ExitMessage

var ole32 = win.Ole32

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

var seasonalAsset = bundled.SeasonalAsset

var openExternalInHelper = win.OpenExternalURL

var allowedMattermostRequest = transport.AllowedRequest
var allowedPostDelete = transport.PostDeletePattern

var allowedPostEdit = transport.PostEditPattern
