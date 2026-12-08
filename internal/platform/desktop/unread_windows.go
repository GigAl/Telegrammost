package desktop

import (
	"syscall"
	"unsafe"
)

var badgeGDI = syscall.NewLazyDLL("gdi32.dll")

func (d *desktop) SetUnread(value bool) {
	d.mu.Lock()
	changed := d.unread != value
	d.unread = value
	d.mu.Unlock()
	if changed {
		d.command(desktopUnread)
	}
}

// Only the tray copy is decorated; the frame and notification retain the logo.
// Called on the UI thread, including after seasonal icon replacement.
func (d *desktop) refreshTrayBadge() {
	if d.exiting {
		return
	}
	d.mu.Lock()
	unread := d.unread
	d.mu.Unlock()
	old := d.trayBadge
	d.trayBadge = 0
	if unread {
		d.trayBadge = createUnreadIcon(d.appIcon, 32)
	}
	n := d.icon()
	call(shell32, "Shell_NotifyIconW", 1, uintptr(unsafe.Pointer(&n)))
	if old != 0 {
		call(user32, "DestroyIcon", old)
	}
}

type badgeBitmapInfo struct {
	Size                     uint32
	Width, Height            int32
	Planes, Bits             uint16
	Compression, ImageSize   uint32
	XResolution, YResolution int32
	Colors, Important        uint32
	Palette                  uint32
}
type badgeIconInfo struct {
	Icon        int32
	X, Y        uint32
	Mask, Color uintptr
}

func createUnreadIcon(base uintptr, size int) uintptr {
	if base == 0 || size < 16 || size > 256 {
		return 0
	}
	dc := call(badgeGDI, "CreateCompatibleDC", 0)
	if dc == 0 {
		return 0
	}
	defer call(badgeGDI, "DeleteDC", dc)
	info := badgeBitmapInfo{Size: 40, Width: int32(size), Height: -int32(size), Planes: 1, Bits: 32}
	var bits uintptr
	bitmap := call(badgeGDI, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == 0 {
		return 0
	}
	defer call(badgeGDI, "DeleteObject", bitmap)
	previous := call(badgeGDI, "SelectObject", dc, bitmap)
	if call(user32, "DrawIconEx", dc, 0, 0, base, uintptr(size), uintptr(size), 0, 0, 3) == 0 {
		call(badgeGDI, "SelectObject", dc, previous)
		return 0
	}
	// GDI drawing does not maintain alpha. Write the badge directly to BGRA.
	pixels := unsafe.Slice((*byte)(nativePointer(bits)), size*size*4)
	radius := float64(size) * 0.23
	center := float64(size) - radius
	inner := radius - float64(size)*0.055
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)+0.5-center, float64(y)+0.5-center
			distance := dx*dx + dy*dy
			if distance > radius*radius {
				continue
			}
			i := (y*size + x) * 4
			pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = 255, 255, 255, 255
			if distance <= inner*inner {
				pixels[i], pixels[i+1], pixels[i+2] = 0xd6, 0x99, 0x36
			}
		}
	}
	call(badgeGDI, "SelectObject", dc, previous)
	mask := call(badgeGDI, "CreateBitmap", uintptr(size), uintptr(size), 1, 1, 0)
	if mask == 0 {
		return 0
	}
	defer call(badgeGDI, "DeleteObject", mask)
	iconInfo := badgeIconInfo{Icon: 1, Mask: mask, Color: bitmap}
	return call(user32, "CreateIconIndirect", uintptr(unsafe.Pointer(&iconInfo)))
}
