package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestPopupDisplaysAndReleasesAvatar(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 80, B: 60, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	d := &desktop{}
	defer d.destroyPopup()
	d.showPopup(notice{title: "Анна Иванова", avatar: encoded.Bytes()}, time.Now())
	if d.popupAvatar == 0 {
		t.Fatal("avatar icon was not created")
	}
	if icon := call(user32, "SendMessageW", d.popupIcon, 0x171, 0, 0); icon != d.popupAvatar {
		t.Fatal("popup did not display avatar")
	}
	var info badgeIconInfo
	if call(user32, "GetIconInfo", d.popupAvatar, uintptr(unsafe.Pointer(&info))) == 0 {
		t.Fatal("invalid native icon")
	}
	call(gdi32, "DeleteObject", info.Mask)
	call(gdi32, "DeleteObject", info.Color)
	d.showPopup(notice{title: "Fallback", avatar: []byte("invalid")}, time.Now())
	if d.popupAvatar != 0 {
		t.Fatal("invalid image did not fall back")
	}
}
