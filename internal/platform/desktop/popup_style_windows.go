package desktop

import (
	"syscall"
	"unsafe"
)

var gdi32 = syscall.NewLazyDLL("gdi32.dll")

func rgb(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

func (d *desktop) stylePopup(dpi uintptr, width, height int32) {
	dark := d.store != nil && d.store.Preferences().Theme == "dark"
	d.popupBgColor, d.popupTextColor, d.popupMutedColor = rgb(246, 250, 254), rgb(34, 49, 67), rgb(109, 128, 148)
	if dark {
		d.popupBgColor, d.popupTextColor, d.popupMutedColor = rgb(29, 42, 57), rgb(233, 240, 248), rgb(158, 176, 194)
	}
	oldBrush := d.popupBrush
	d.popupBrush = call(gdi32, "CreateSolidBrush", uintptr(d.popupBgColor))
	if oldBrush != 0 {
		call(gdi32, "DeleteObject", oldBrush)
	}
	font := func(size, weight int32) uintptr {
		return call(gdi32, "CreateFontW", uintptr(-size*int32(dpi)/96), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	}
	oldFonts := []uintptr{d.popupFont, d.popupTitleFont, d.popupSmallFont, d.popupCloseFont}
	d.popupFont, d.popupTitleFont, d.popupSmallFont, d.popupCloseFont = font(14, 400), font(13, 600), font(11, 400), font(20, 400)
	for control, f := range map[uintptr]uintptr{d.popupTitle: d.popupTitleFont, d.popupSubtitle: d.popupSmallFont, d.popupBody: d.popupFont, d.popupHint: d.popupSmallFont, d.popupClose: d.popupCloseFont, d.popupReply: d.popupFont, d.popupSend: d.popupSmallFont} {
		call(user32, "SendMessageW", control, 0x30, f, 1)
	}
	for _, f := range oldFonts {
		if f != 0 {
			call(gdi32, "DeleteObject", f)
		}
	}
	// Slight translucency, with no full-size background image or extra WebView.
	call(user32, "SetLayeredWindowAttributes", d.popup, 0, 245, 2)
	corner := uint32(2)
	dwm := syscall.NewLazyDLL("dwmapi.dll")
	if proc := dwm.NewProc("DwmSetWindowAttribute"); proc.Find() == nil {
		proc.Call(d.popup, 33, uintptr(unsafe.Pointer(&corner)), 4)
	}
	d.popupRadius = 20 * int32(dpi) / 96
	radius := uintptr(d.popupRadius)
	region := call(gdi32, "CreateRoundRectRgn", 0, 0, uintptr(width+1), uintptr(height+1), radius, radius)
	if region != 0 && call(user32, "SetWindowRgn", d.popup, region, 1) == 0 {
		call(gdi32, "DeleteObject", region)
	}
	call(user32, "InvalidateRect", d.popup, 0, 1)
}

type nativePaint struct {
	DC              uintptr
	Erase           int32
	Rect            winRect
	Restore, Update int32
	Reserved        [32]byte
}

func (d *desktop) paintPopup(h uintptr) {
	var paint nativePaint
	dc := call(user32, "BeginPaint", h, uintptr(unsafe.Pointer(&paint)))
	defer call(user32, "EndPaint", h, uintptr(unsafe.Pointer(&paint)))
	var rect winRect
	call(user32, "GetClientRect", h, uintptr(unsafe.Pointer(&rect)))
	brush := d.popupBrush
	if brush == 0 {
		brush = call(user32, "GetSysColorBrush", 5)
	}
	call(user32, "FillRect", dc, uintptr(unsafe.Pointer(&rect)), brush)
	border := rgb(212, 225, 237)
	if d.popupBgColor == rgb(29, 42, 57) {
		border = rgb(63, 80, 99)
	}
	pen := call(gdi32, "CreatePen", 0, 1, uintptr(border))
	oldPen := call(gdi32, "SelectObject", dc, pen)
	oldBrush := call(gdi32, "SelectObject", dc, brush)
	call(gdi32, "RoundRect", dc, 0, 0, uintptr(rect.Right), uintptr(rect.Bottom), uintptr(d.popupRadius), uintptr(d.popupRadius))
	call(gdi32, "SelectObject", dc, oldPen)
	call(gdi32, "SelectObject", dc, oldBrush)
	call(gdi32, "DeleteObject", pen)
}

func (d *desktop) popupControlColor(dc, control uintptr) uintptr {
	color := d.popupMutedColor
	if control == d.popupTitle || control == d.popupBody || control == d.popupReply {
		color = d.popupTextColor
	}
	if control == d.popupHint {
		color = rgb(61, 151, 207)
	}
	call(gdi32, "SetTextColor", dc, uintptr(color))
	call(gdi32, "SetBkMode", dc, 1)
	if d.popupBrush != 0 {
		return d.popupBrush
	}
	return call(user32, "GetSysColorBrush", 5)
}

func (d *desktop) freePopupStyle() {
	for _, object := range []uintptr{d.popupFont, d.popupTitleFont, d.popupSmallFont, d.popupCloseFont, d.popupBrush} {
		if object != 0 {
			call(gdi32, "DeleteObject", object)
		}
	}
	d.popupFont, d.popupTitleFont, d.popupSmallFont, d.popupCloseFont, d.popupBrush = 0, 0, 0, 0, 0
}
