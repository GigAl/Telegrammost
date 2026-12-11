package desktop

import (
	"sync"
	"testing"
	"unsafe"
)

func TestNativeOutputBuffersFromFreshGoroutines(t *testing.T) {
	var workers sync.WaitGroup
	for i := 0; i < 128; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			var tick uint64
			call(kernel32, "GetSystemTimeAsFileTime", uintptr(unsafe.Pointer(&tick)))
			if tick == 0 {
				t.Error("Windows did not update the output buffer")
			}
			var memory struct {
				before uint64
				info   struct{ Size, Tick uint32 }
				after  uint64
			}
			memory.before, memory.after = 0x12345678, 0xabcdef01
			memory.info.Size = 8
			if call(user32, "GetLastInputInfo", uintptr(unsafe.Pointer(&memory.info))) == 0 {
				t.Error("GetLastInputInfo failed")
			}
			if memory.info.Size != 8 || memory.before != 0x12345678 || memory.after != 0xabcdef01 {
				t.Error("native call corrupted memory around its output buffer")
			}
		}()
	}
	workers.Wait()
}
