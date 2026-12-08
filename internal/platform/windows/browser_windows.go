package windows

import (
	"fmt"
	"runtime"
	"unsafe"

	"telegrammost/internal/domain"
)

type ShellExecuteInfo struct {
	Size, Mask                        uint32
	Window                            uintptr
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance, IDList                  uintptr
	Class                             *uint16
	ClassKey                          uintptr
	HotKey                            uint32
	Icon, Process                     uintptr
}

func OpenExternalURL(link string) error {
	safe, err := domain.ExternalHTTPURL(link)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr := Call(Ole32, "CoInitializeEx", 0, 6) // STA | COINIT_DISABLE_OLE1DDE
	if int32(uint32(hr)) < 0 {
		return fmt.Errorf("shell COM initialization failed")
	}
	defer Call(Ole32, "CoUninitialize")
	verb, target := Wide("open"), Wide(safe)
	info := ShellExecuteInfo{Mask: 0x500, Verb: verb, File: target, Show: 1}
	info.Size = uint32(unsafe.Sizeof(info))
	result := Call(Shell32, "ShellExecuteExW", uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	runtime.KeepAlive(info)
	if result == 0 {
		return fmt.Errorf("browser launch failed")
	}
	return nil
}
