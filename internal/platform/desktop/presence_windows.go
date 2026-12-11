package desktop

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var wtsapi32 = syscall.NewLazyDLL("wtsapi32.dll")

func (d *desktop) PresenceChanges() <-chan struct{} { return d.presenceChanges }

func (d *desktop) signalPresenceChange() {
	select {
	case d.presenceChanges <- struct{}{}:
	default:
	}
}

// Presence samples the entire current Windows session, independently of the
// chat window. Querying WTS also handles startup while locked and missed events.
func (d *desktop) Presence() (idle time.Duration, unavailable bool, err error) {
	var buffer unsafe.Pointer
	var size uint32
	// WTS_CURRENT_SERVER_HANDLE, WTS_CURRENT_SESSION, WTSSessionInfoEx.
	if call(wtsapi32, "WTSQuerySessionInformationW", 0, 0xffffffff, 25,
		uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&size))) == 0 {
		return 0, false, fmt.Errorf("query Windows session failed")
	}
	defer call(wtsapi32, "WTSFreeMemory", uintptr(buffer))
	// Prefix of WTSINFOEXW on Windows x64; its union is aligned to 8 bytes.
	type sessionPrefix struct {
		Level, Padding, SessionID, State uint32
		Flags                            int32
	}
	if buffer == nil || size < uint32(unsafe.Sizeof(sessionPrefix{})) {
		return 0, false, fmt.Errorf("short Windows session information")
	}
	info := *(*sessionPrefix)(buffer)
	if info.Level != 1 || info.Flags < 0 {
		return 0, false, fmt.Errorf("unknown Windows session state")
	}
	// WTSActive=0, WTS_SESSIONSTATE_LOCK=0. Disconnected sessions are away too.
	if info.State != 0 || info.Flags == 0 {
		return 0, true, nil
	}
	input := struct{ Size, Tick uint32 }{Size: 8}
	if call(user32, "GetLastInputInfo", uintptr(unsafe.Pointer(&input))) == 0 {
		return 0, false, fmt.Errorf("GetLastInputInfo failed")
	}
	now := uint32(call(kernel32, "GetTickCount"))
	return inputIdle(now, input.Tick), false, nil
}

func inputIdle(now, last uint32) time.Duration {
	// DWORD subtraction handles GetTickCount wrapping after ~49.7 days.
	return time.Duration(now-last) * time.Millisecond
}
