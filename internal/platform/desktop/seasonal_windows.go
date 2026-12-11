package desktop

import (
	"log"
	"runtime"
	"time"
	"unsafe"
)

func seasonalIcon(key string, size int) uintptr {
	suffix := "small"
	if size == 32 {
		suffix = "large"
	}
	data, err := seasonalAsset(key, suffix)
	if err != nil || len(data) == 0 {
		return 0
	}
	icon := call(user32, "CreateIconFromResourceEx", uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x30000, uintptr(size), uintptr(size), 0)
	runtime.KeepAlive(data)
	return icon
}

// Called only on the native UI thread. Replaced HICONs are released after swap.
func (d *desktop) refreshSeasonalLogo(now time.Time) {
	if d.exiting || d.frame == 0 || d.window == 0 {
		return
	}
	key := seasonalLogo(now)
	if key == d.logoKey {
		return
	}
	large, small := d.baseIcon, d.baseIcon
	if key != "default" {
		large, small = seasonalIcon(key, 32), seasonalIcon(key, 16)
		if large == 0 || small == 0 {
			if large != 0 {
				call(user32, "DestroyIcon", large)
			}
			if small != 0 {
				call(user32, "DestroyIcon", small)
			}
			log.Print("seasonal icon creation failed")
			return
		}
	}
	oldLarge, oldSmall := d.logoLarge, d.logoSmall
	call(user32, "SendMessageW", d.frame, 0x80, 1, large)
	call(user32, "SendMessageW", d.frame, 0x80, 0, small)
	d.appIcon = large
	if d.popup != 0 && d.popupIcon != 0 && d.popupAvatar == 0 {
		call(user32, "SendMessageW", d.popupIcon, 0x170, large, 0)
	}
	d.refreshTrayBadge()
	d.logoLarge, d.logoSmall = 0, 0
	if key != "default" {
		d.logoLarge, d.logoSmall = large, small
	}
	d.logoKey = key
	if oldLarge != 0 {
		call(user32, "DestroyIcon", oldLarge)
	}
	if oldSmall != 0 {
		call(user32, "DestroyIcon", oldSmall)
	}
}
