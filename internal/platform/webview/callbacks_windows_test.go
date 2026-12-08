package webview

import (
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWebViewLinkCallbacksReturnBeforeBrowserLaunchFinishes(t *testing.T) {
	queued := make(chan string, 8)
	var table [64]uintptr
	core := &comObject{vtable: &table}
	captured := map[int]*comHandler{}
	table[3] = syscall.NewCallback(func(this, out uintptr) uintptr { return 0x80004005 })
	for _, index := range []int{7, 44, 59, 25} {
		i := index
		table[index] = syscall.NewCallback(func(this, handler, token uintptr) uintptr {
			captured[i] = (*comHandler)(nativePointer(handler))
			return 0
		})
	}
	v := &webView{core: core, address: "http://127.0.0.1:8765/#key=test", openExternal: func(link string) { queued <- link }}
	v.configure()
	for _, index := range []int{44, 7} {
		var argsTable [64]uintptr
		args := &comObject{vtable: &argsTable}
		handled := false
		argsTable[3] = syscall.NewCallback(func(this, out uintptr) uintptr {
			text := syscall.StringToUTF16("https://example.com/path?private=not-logged")
			ptr := call(ole32, "CoTaskMemAlloc", uintptr(len(text)*2))
			copy(unsafe.Slice((*uint16)(nativePointer(ptr)), len(text)), text)
			*(*uintptr)(nativePointer(out)) = ptr
			return 0
		})
		initiated := 4
		if index == 44 {
			initiated = 8
		}
		argsTable[initiated] = syscall.NewCallback(func(this, out uintptr) uintptr { *(*int32)(nativePointer(out)) = 1; return 0 })
		cancelled := 8
		if index == 44 {
			cancelled = 6
		}
		argsTable[cancelled] = syscall.NewCallback(func(this, value uintptr) uintptr { handled = value == 1; return 0 })
		returned := make(chan struct{})
		go func() { captured[index].invoke(0, uintptr(unsafe.Pointer(args))); close(returned) }()
		select {
		case <-returned:
		case <-time.After(time.Second):
			t.Fatal("WebView callback waits for browser")
		}
		if !handled {
			t.Fatal("external navigation was not intercepted")
		}
	}
	select {
	case <-queued:
	case <-time.After(time.Second):
		t.Fatal("link was not queued")
	}
}

func TestDroppedLocalFilesAreCancelledWithoutBrowserLaunch(t *testing.T) {
	var table [64]uintptr
	core := &comObject{vtable: &table}
	captured := map[int]*comHandler{}
	table[3] = syscall.NewCallback(func(this, out uintptr) uintptr { return 0x80004005 })
	for _, index := range []int{7, 44, 59, 25} {
		i := index
		table[index] = syscall.NewCallback(func(this, handler, token uintptr) uintptr {
			captured[i] = (*comHandler)(nativePointer(handler))
			return 0
		})
	}
	launches := 0
	v := &webView{core: core, address: "http://127.0.0.1:8765/#key=test", openExternal: func(string) { launches++ }}
	v.configure()
	for _, index := range []int{7, 44} {
		for _, link := range []string{"file:///C:/Users/Test/Downloads/video.mp4", "file:///C:/Photos/image.png", "data:video/mp4;base64,AAAA"} {
			var argsTable [64]uintptr
			args := &comObject{vtable: &argsTable}
			handled := false
			argsTable[3] = syscall.NewCallback(func(this, out uintptr) uintptr {
				value := syscall.StringToUTF16(link)
				ptr := call(ole32, "CoTaskMemAlloc", uintptr(len(value)*2))
				copy(unsafe.Slice((*uint16)(nativePointer(ptr)), len(value)), value)
				*(*uintptr)(nativePointer(out)) = ptr
				return 0
			})
			initiated, cancelled := 4, 8
			if index == 44 {
				initiated, cancelled = 8, 6
			}
			argsTable[initiated] = syscall.NewCallback(func(this, out uintptr) uintptr { *(*int32)(nativePointer(out)) = 1; return 0 })
			argsTable[cancelled] = syscall.NewCallback(func(this, value uintptr) uintptr { handled = value == 1; return 0 })
			captured[index].invoke(0, uintptr(unsafe.Pointer(args)))
			if !handled || launches != 0 {
				t.Fatalf("local file treated as browser link: callback=%d handled=%v launches=%d", index, handled, launches)
			}
		}
	}
}
