package desktop

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"unsafe"
)

// Decode a bounded server picture into a native icon; the caller owns the HICON.
func avatarIcon(data []byte, size int) uintptr {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 2048 || config.Height > 2048 {
		return 0
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	dc := call(gdi32, "CreateCompatibleDC", 0)
	if dc == 0 {
		return 0
	}
	defer call(gdi32, "DeleteDC", dc)
	info := badgeBitmapInfo{Size: 40, Width: int32(size), Height: -int32(size), Planes: 1, Bits: 32}
	var bits uintptr
	bitmap := call(gdi32, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return 0
	}
	defer call(gdi32, "DeleteObject", bitmap)
	if bits == 0 {
		return 0
	}
	pixels := unsafe.Slice((*byte)(nativePointer(bits)), size*size*4)
	bounds := img.Bounds()
	side := bounds.Dx()
	if bounds.Dy() < side {
		side = bounds.Dy()
	}
	left, top := bounds.Min.X+(bounds.Dx()-side)/2, bounds.Min.Y+(bounds.Dy()-side)/2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			r, g, b, a := img.At(left+x*side/size, top+y*side/size).RGBA()
			i := (y*size + x) * 4
			pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(b>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	mask := call(gdi32, "CreateBitmap", uintptr(size), uintptr(size), 1, 1, 0)
	if mask == 0 {
		return 0
	}
	defer call(gdi32, "DeleteObject", mask)
	icon := badgeIconInfo{Icon: 1, Mask: mask, Color: bitmap}
	return call(user32, "CreateIconIndirect", uintptr(unsafe.Pointer(&icon)))
}
