package desktop

import (
	"runtime"
	"unsafe"

	bundled "telegrammost/internal/assets"
)

func createAppIcon(size int) uintptr {
	icon := call(user32, "LoadImageW", call(kernel32, "GetModuleHandleW", 0), 1, 1, uintptr(size), uintptr(size), 0)
	if icon != 0 {
		return icon
	}
	data, err := bundled.IconFrame(size)
	if err != nil || len(data) == 0 {
		return 0
	}
	icon = call(user32, "CreateIconFromResourceEx", uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0)
	runtime.KeepAlive(data)
	return icon
}
