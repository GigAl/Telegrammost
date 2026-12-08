package webview

import (
	"syscall"
	"testing"
)

func TestWebViewFocusDoesNotReenter(t *testing.T) {
	var table [64]uintptr
	object := &comObject{vtable: &table}
	v := &webView{controller: object, shown: true}
	calls := 0
	table[12] = syscall.NewCallback(func(this, reason uintptr) uintptr { calls++; v.focus(); return 0 })
	v.focus()
	if calls != 1 || v.focusing {
		t.Fatal("recursive focus operation", calls)
	}
	v.shown = false
	v.focus()
	if calls != 1 {
		t.Fatal("hidden WebView must not take focus")
	}
}
func TestWebViewCloseDetachesBeforeNativeCallbacks(t *testing.T) {
	var table [64]uintptr
	object := &comObject{vtable: &table}
	v := &webView{controller: object, shown: true}
	closed, released, unexpected := 0, 0, 0
	table[2] = syscall.NewCallback(func(this uintptr) uintptr { released++; return 0 })
	table[23] = syscall.NewCallback(func(this uintptr) uintptr { unexpected++; return 0 })
	table[24] = syscall.NewCallback(func(this uintptr) uintptr {
		closed++
		v.positionChanged()
		v.resize()
		v.visible(true)
		v.focus()
		v.close()
		return 0
	})
	v.close()
	v.positionChanged()
	v.close()
	if closed != 1 || released != 1 || unexpected != 0 || v.controller != nil || !v.closed {
		t.Fatal("closed controller reused", closed, released, unexpected)
	}
}
