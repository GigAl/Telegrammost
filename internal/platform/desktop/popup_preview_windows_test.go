package desktop

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Optional rendering QA of our own popup, without capturing other applications.
func TestPopupStylePreview(t *testing.T) {
	dir := os.Getenv("TELEGRAMMOST_POPUP_PREVIEW_DIR")
	if dir == "" {
		t.Skip("optional preview artifact")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	os.MkdirAll(dir, 0700)
	icon := createAppIcon(32)
	defer call(user32, "DestroyIcon", icon)
	s := newStorage(t.TempDir())
	d := &desktop{store: s, appIcon: icon}
	defer d.destroyPopup()
	for _, theme := range []string{"light", "dark"} {
		pref := s.Preferences()
		pref.Theme = theme
		s.SaveSettings(pref)
		d.showPopup(notice{title: "Общий канал", body: "Анна Иванова: Отправила обновлённый документ. Посмотрите, пожалуйста."}, time.Now())
		var alpha byte
		var key, flags uint32
		if call(user32, "GetLayeredWindowAttributes", d.popup, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags))) == 0 || alpha != 245 || flags&2 == 0 {
			t.Fatal("popup translucency unavailable")
		}
		call(user32, "RedrawWindow", d.popup, 0, 0, 0x185)
		var rect winRect
		call(user32, "GetClientRect", d.popup, uintptr(unsafe.Pointer(&rect)))
		width, height := int(rect.Right), int(rect.Bottom)
		dc := call(user32, "GetDC", d.popup)
		mem := call(gdi32, "CreateCompatibleDC", dc)
		header := struct {
			Size                   uint32
			Width, Height          int32
			Planes, Bits           uint16
			Compression, ImageSize uint32
			X, Y                   int32
			Used, Important        uint32
		}{Size: 40, Width: int32(width), Height: -int32(height), Planes: 1, Bits: 32}
		var bits unsafe.Pointer
		bitmap := call(gdi32, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if bitmap == 0 || bits == nil {
			t.Fatal("preview buffer unavailable")
		}
		previous := call(gdi32, "SelectObject", mem, bitmap)
		if call(user32, "PrintWindow", d.popup, mem, 2) == 0 {
			t.Fatal("popup rendering failed")
		}
		raw := unsafe.Slice((*byte)(bits), width*height*4)
		img := image.NewRGBA(image.Rect(0, 0, width, height))
		for p := 0; p < len(raw); p += 4 {
			img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = raw[p+2], raw[p+1], raw[p], 255
		}
		file, err := os.Create(filepath.Join(dir, "popup-"+theme+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(file, img); err != nil {
			t.Fatal(err)
		}
		file.Close()
		call(gdi32, "SelectObject", mem, previous)
		call(gdi32, "DeleteObject", bitmap)
		call(gdi32, "DeleteDC", mem)
		call(user32, "ReleaseDC", d.popup, dc)
	}
}
