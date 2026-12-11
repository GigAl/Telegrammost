package webview

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

//go:noinline
func growNativeCallbackStack(depth int) byte {
	var padding [1024]byte
	padding[depth%len(padding)] = byte(depth)
	if depth > 0 {
		padding[0] = growNativeCallbackStack(depth - 1)
	} else {
		runtime.GC()
	}
	runtime.KeepAlive(&padding)
	return padding[0]
}

func TestCOMOutputSurvivesCallbackStackGrowth(t *testing.T) {
	var table [64]uintptr
	table[3] = syscall.NewCallback(func(this, out uintptr) uintptr {
		growNativeCallbackStack(96)
		*(*uint64)(nativePointer(out)) = 0x123456789abcdef0
		return 0
	})
	object := &comObject{vtable: &table}
	for i := 0; i < 32; i++ {
		done := make(chan bool, 1)
		go func() {
			var result uint64
			hr := comCall(object, 3, uintptr(unsafe.Pointer(&result)))
			done <- hr == 0 && result == 0x123456789abcdef0
		}()
		if !<-done {
			t.Fatal("COM wrote through a stale output pointer after callback stack growth")
		}
	}
}
