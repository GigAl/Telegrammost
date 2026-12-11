package windows

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func Wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// Keep Go buffers passed as native addresses alive and off movable stacks.
//
//go:uintptrescapes
func Call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	v, _, _ := d.NewProc(name).Call(args...)
	return v
}

func cryptData(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("Empty data")
	}
	in := dataBlob{uint32(len(data)), &data[0]}
	var out dataBlob
	name := "CryptProtectData"
	if decrypt {
		name = "CryptUnprotectData"
	}
	v, _, err := Crypt32.NewProc(name).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(data)
	if v == 0 {
		return nil, fmt.Errorf("Windows DPAPI: %w", err)
	}
	defer Call(Kernel32, "LocalFree", uintptr(unsafe.Pointer(out.Data)))
	result := append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
	return result, nil
}

func ProtectData(data []byte) ([]byte, error) { return cryptData(data, false) }

func UnprotectData(data []byte) ([]byte, error) { return cryptData(data, true) }

func SetAutostart(enable bool) error {
	var key syscall.Handle
	path := Wide(`Software\Microsoft\Windows\CurrentVersion\Run`)
	result := Call(Advapi32, "RegCreateKeyExW", ^uintptr(0x7ffffffe), uintptr(unsafe.Pointer(path)), 0, 0, 0, 0x2, 0, uintptr(unsafe.Pointer(&key)), 0)
	if result != 0 {
		return syscall.Errno(result)
	}
	defer Call(Advapi32, "RegCloseKey", uintptr(key))
	name := Wide("Telegrammost")
	if !enable {
		result = Call(Advapi32, "RegDeleteValueW", uintptr(key), uintptr(unsafe.Pointer(name)))
		if result == 2 {
			return nil
		}
	} else {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		value := syscall.StringToUTF16(`"` + exe + `" -background`)
		result = Call(Advapi32, "RegSetValueExW", uintptr(key), uintptr(unsafe.Pointer(name)), 0, 1, uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
	}
	if result != 0 {
		return syscall.Errno(result)
	}
	return nil
}

// COM/Win32 callbacks supply native addresses as uintptr. These point into
// memory owned by Windows (or a retained callback object), not transient Go
// pointer arithmetic. Reinterpret the address using the platform pointer size.
func NativePointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

var (
	User32   = syscall.NewLazyDLL("user32.dll")
	Shell32  = syscall.NewLazyDLL("shell32.dll")
	Kernel32 = syscall.NewLazyDLL("kernel32.dll")
	Crypt32  = syscall.NewLazyDLL("crypt32.dll")
	Advapi32 = syscall.NewLazyDLL("advapi32.dll")
	Ole32    = syscall.NewLazyDLL("ole32.dll")
)

type Protector struct{}

func (Protector) Protect(b []byte) ([]byte, error)   { return ProtectData(b) }
func (Protector) Unprotect(b []byte) ([]byte, error) { return UnprotectData(b) }

type Rect struct{ Left, Top, Right, Bottom int32 }

type dataBlob struct {
	Size uint32
	Data *byte
}
