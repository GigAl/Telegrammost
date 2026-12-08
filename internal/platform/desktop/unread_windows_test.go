package desktop

import (
	"testing"
	"unsafe"
)

func TestUnreadIconOverlayAndReset(t *testing.T) {
	base := createAppIcon(32)
	if base == 0 {
		t.Fatal("base icon unavailable")
	}
	defer call(user32, "DestroyIcon", base)
	d := &desktop{appIcon: base}
	d.SetUnread(true)
	d.refreshTrayBadge()
	if d.trayBadge == 0 || d.icon().Icon == base {
		t.Fatal("tray did not acquire a decorated icon")
	}
	defer func() {
		if d.trayBadge != 0 {
			call(user32, "DestroyIcon", d.trayBadge)
		}
	}()
	var info badgeIconInfo
	if call(user32, "GetIconInfo", d.trayBadge, uintptr(unsafe.Pointer(&info))) == 0 {
		t.Fatal("invalid badge icon")
	}
	defer call(badgeGDI, "DeleteObject", info.Color)
	defer call(badgeGDI, "DeleteObject", info.Mask)
	dc := call(badgeGDI, "CreateCompatibleDC", 0)
	defer call(badgeGDI, "DeleteDC", dc)
	bitmapInfo := badgeBitmapInfo{Size: 40, Width: 32, Height: -32, Planes: 1, Bits: 32}
	pixels := make([]byte, 32*32*4)
	if call(badgeGDI, "GetDIBits", dc, info.Color, 0, 32, uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bitmapInfo)), 0) == 0 {
		t.Fatal("badge pixels unavailable")
	}
	i := (25*32 + 25) * 4
	if pixels[i] != 0xd6 || pixels[i+1] != 0x99 || pixels[i+2] != 0x36 || pixels[i+3] != 255 {
		t.Fatalf("missing opaque blue badge: %v", pixels[i:i+4])
	}
	visibleBase := 0
	for y := 0; y < 24; y++ {
		for x := 0; x < 16; x++ {
			if pixels[(y*32+x)*4+3] > 0 {
				visibleBase++
			}
		}
	}
	if visibleBase < 20 {
		t.Fatal("overlay erased base icon alpha")
	}
	d.SetUnread(false)
	d.refreshTrayBadge()
	if d.trayBadge != 0 || d.icon().Icon != base {
		t.Fatal("read state did not restore original tray icon")
	}
}
