package webview

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	bundled "telegrammost/internal/assets"
	"telegrammost/internal/domain"
	win "telegrammost/internal/platform/windows"
)

// Microsoft.Web.WebView2 1.0.2903.40, x64, Authenticode verified at build time.
// Loaded through the Windows DLL loader, never mapped manually into memory.
var webViewLoader = bundled.WebViewLoader

var ole32 = syscall.NewLazyDLL("ole32.dll")

type comObject struct{ vtable *[64]uintptr }

// COM output parameters must not point into a stack that can move during the call.
//
//go:uintptrescapes
func comCall(object *comObject, index int, args ...uintptr) uintptr {
	if object == nil {
		return 0x80004003
	}
	params := append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)
	hr, _, _ := syscall.SyscallN(object.vtable[index], params...)
	runtime.KeepAlive(object)
	return hr
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

type comGUID [16]byte

func parseGUID(s string) comGUID {
	data, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(data) != 16 {
		panic("invalid COM GUID")
	}
	return comGUID{data[3], data[2], data[1], data[0], data[5], data[4], data[7], data[6], data[8], data[9], data[10], data[11], data[12], data[13], data[14], data[15]}
}

var iidIUnknown = parseGUID("00000000-0000-0000-c000-000000000046")

type comHandler struct {
	vtable *[4]uintptr
	refs   atomic.Int32
	iid    comGUID
	invoke func(uintptr, uintptr) uintptr
}

var handlerVTable = [4]uintptr{
	syscall.NewCallback(func(this, iid, out uintptr) uintptr {
		if out == 0 {
			return 0x80004003
		}
		*(*uintptr)(nativePointer(out)) = 0
		h := (*comHandler)(nativePointer(this))
		id := *(*comGUID)(nativePointer(iid))
		if id != iidIUnknown && id != h.iid {
			return 0x80004002
		}
		*(*uintptr)(nativePointer(out)) = this
		h.refs.Add(1)
		return 0
	}),
	syscall.NewCallback(func(this uintptr) uintptr { return uintptr((*comHandler)(nativePointer(this)).refs.Add(1)) }),
	syscall.NewCallback(func(this uintptr) uintptr { return uintptr((*comHandler)(nativePointer(this)).refs.Add(-1)) }),
	syscall.NewCallback(func(this, arg1, arg2 uintptr) uintptr { return (*comHandler)(nativePointer(this)).invoke(arg1, arg2) }),
}

type webView struct {
	window                        uintptr
	environment, controller, core *comObject
	loader                        *syscall.DLL
	handlers                      []*comHandler
	address                       string
	onError                       func(error)
	onClose                       func()
	openExternal                  func(string)
	closed                        bool
	shown, focusing               bool
}

func (v *webView) handler(iid string, fn func(uintptr, uintptr) uintptr) *comHandler {
	h := &comHandler{vtable: &handlerVTable, iid: parseGUID(iid), invoke: fn}
	h.refs.Store(1)
	v.handlers = append(v.handlers, h)
	return h
}

func ensureWebViewLoader(profile string) (string, error) {
	dir := filepath.Join(profile, "Native", "WebView2-1.0.2903.40")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "WebView2Loader.dll")
	if existing, err := os.ReadFile(path); err == nil && sha256.Sum256(existing) == sha256.Sum256(webViewLoader) {
		return path, nil
	}
	tmp, err := os.CreateTemp(dir, ".loader-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(webViewLoader); err != nil {
		tmp.Close()
		return "", err
	}
	if err = tmp.Close(); err != nil {
		return "", err
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

func Start(window uintptr, address, profile string, onError func(error), onClose func(), openExternal func(string)) (*webView, error) {
	path, err := ensureWebViewLoader(profile)
	if err != nil {
		return nil, err
	}
	loader, err := syscall.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	create, err := loader.FindProc("CreateCoreWebView2EnvironmentWithOptions")
	if err != nil {
		loader.Release()
		return nil, err
	}
	v := &webView{window: window, address: address, loader: loader, onError: onError, onClose: onClose, openExternal: openExternal}
	completed := v.handler("4e8a3389-c9d8-4bd2-b6b5-124fee6cc14d", func(hr, environment uintptr) uintptr {
		if v.closed {
			return 0
		}
		if failed(hr) || environment == 0 {
			v.onError(fmt.Errorf("WebView2 Environment: HRESULT 0x%08x. Установите Microsoft Edge WebView2 Runtime", uint32(hr)))
			return 0
		}
		v.environment = (*comObject)(nativePointer(environment))
		comCall(v.environment, 1)
		controllerReady := v.handler("6c4819f3-c9b7-4260-8127-c9f5bde7f68c", func(hr, controller uintptr) uintptr {
			if v.closed {
				return 0
			}
			if failed(hr) || controller == 0 {
				v.onError(fmt.Errorf("WebView2 Controller: HRESULT 0x%08x", uint32(hr)))
				return 0
			}
			v.controller = (*comObject)(nativePointer(controller))
			comCall(v.controller, 1)
			result := comCall(v.controller, 25, uintptr(unsafe.Pointer(&v.core)))
			if failed(result) || v.core == nil {
				v.onError(fmt.Errorf("WebView2 Core: HRESULT 0x%08x", uint32(result)))
				return 0
			}
			v.configure()
			v.resize()
			v.visible(call(user32, "IsWindowVisible", v.window) != 0)
			if result = comCall(v.core, 5, uintptr(unsafe.Pointer(wide(v.address)))); failed(result) {
				v.onError(fmt.Errorf("WebView2 Navigate: HRESULT 0x%08x", uint32(result)))
			}
			return 0
		})
		if result := comCall(v.environment, 3, v.window, uintptr(unsafe.Pointer(controllerReady))); failed(result) {
			v.onError(fmt.Errorf("WebView2 CreateController: HRESULT 0x%08x", uint32(result)))
		}
		return 0
	})
	dataPath := wide(filepath.Join(profile, "WebView2"))
	hr, _, _ := create.Call(0, uintptr(unsafe.Pointer(dataPath)), 0, uintptr(unsafe.Pointer(completed)))
	runtime.KeepAlive(dataPath)
	if failed(hr) {
		loader.Release()
		return nil, fmt.Errorf("WebView2 CreateEnvironment: HRESULT 0x%08x", uint32(hr))
	}
	return v, nil
}

func comString(object *comObject, index int) string {
	var data *uint16
	if failed(comCall(object, index, uintptr(unsafe.Pointer(&data)))) || data == nil {
		return ""
	}
	defer call(ole32, "CoTaskMemFree", uintptr(unsafe.Pointer(data)))
	buffer := unsafe.Slice(data, 1<<20)
	n := 0
	for n < len(buffer) && buffer[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(buffer[:n])
}

func (v *webView) queueExternalLink(link string) {
	// A dropped local file can surface as a cancelled file:// navigation. It
	// must never be treated as a failed HTTP browser launch (or shell-executed).
	safe, err := domain.ExternalHTTPURL(link)
	if err != nil {
		return
	}
	if v.openExternal != nil {
		v.openExternal(safe)
	}
}

func (v *webView) configure() {
	log.Print("webview controller ready")
	var settings *comObject
	if !failed(comCall(v.core, 3, uintptr(unsafe.Pointer(&settings)))) && settings != nil {
		comCall(settings, 10, 0) // no browser status bar
		comCall(settings, 16, 0) // no host objects exposed to messages
		comCall(settings, 2)
	}
	navigation := v.handler("9adbe429-f36d-432b-9ddc-f8881fbd76e3", func(sender, args uintptr) uintptr {
		a := (*comObject)(nativePointer(args))
		link := comString(a, 3)
		base, _ := url.Parse(v.address)
		target, err := url.Parse(link)
		if err == nil && target.Scheme == base.Scheme && target.Host == base.Host {
			return 0
		}
		if strings.HasPrefix(link, "blob:"+base.Scheme+"://"+base.Host+"/") {
			return 0
		}
		comCall(a, 8, 1)
		var userInitiated int32
		comCall(a, 4, uintptr(unsafe.Pointer(&userInitiated)))
		if userInitiated != 0 {
			v.queueExternalLink(link)
		}
		return 0
	})
	newWindow := v.handler("d4c185fe-c81c-4989-97af-2d3fa7ab5651", func(sender, args uintptr) uintptr {
		a := (*comObject)(nativePointer(args))
		comCall(a, 6, 1)
		var userInitiated int32
		comCall(a, 8, uintptr(unsafe.Pointer(&userInitiated)))
		if userInitiated != 0 {
			v.queueExternalLink(comString(a, 3))
		}
		return 0
	})
	closeWindow := v.handler("5c19e9e0-092f-486b-affa-ca8231913039", func(sender, args uintptr) uintptr { v.onClose(); return 0 })
	processFailed := v.handler("79e0aea4-990b-42d9-aa1d-0fcc2e5bc7f1", func(sender, args uintptr) uintptr {
		var kind int32
		comCall((*comObject)(nativePointer(args)), 3, uintptr(unsafe.Pointer(&kind)))
		log.Printf("webview process failed kind=%d", kind)
		return 0
	})
	var token int64
	comCall(v.core, 7, uintptr(unsafe.Pointer(navigation)), uintptr(unsafe.Pointer(&token)))
	comCall(v.core, 44, uintptr(unsafe.Pointer(newWindow)), uintptr(unsafe.Pointer(&token)))
	comCall(v.core, 59, uintptr(unsafe.Pointer(closeWindow)), uintptr(unsafe.Pointer(&token)))
	comCall(v.core, 25, uintptr(unsafe.Pointer(processFailed)), uintptr(unsafe.Pointer(&token)))
}

func (v *webView) resize() {
	if v == nil || v.controller == nil || v.closed {
		return
	}
	var bounds winRect
	call(user32, "GetClientRect", v.window, uintptr(unsafe.Pointer(&bounds)))
	comCall(v.controller, 6, uintptr(unsafe.Pointer(&bounds)))
}

func (v *webView) visible(show bool) {
	if v == nil || v.controller == nil || v.closed {
		return
	}
	value := uintptr(0)
	if show {
		value = 1
	}
	v.shown = show
	if hr := comCall(v.controller, 4, value); failed(hr) {
		log.Printf("webview visibility failed show=%t HRESULT=0x%08x", show, uint32(hr))
	}
}

func (v *webView) focus() {
	if v == nil || v.controller == nil || v.closed || !v.shown || v.focusing {
		return
	}
	v.focusing = true
	defer func() { v.focusing = false }()
	if hr := comCall(v.controller, 12, 0); failed(hr) {
		log.Printf("webview focus failed HRESULT=0x%08x", uint32(hr))
	}
}

func (v *webView) positionChanged() {
	if v == nil || v.controller == nil || v.closed {
		return
	}
	comCall(v.controller, 23)
}

func (v *webView) close() {
	if v == nil || v.closed {
		return
	}
	v.closed = true
	v.shown = false
	core, controller, environment := v.core, v.controller, v.environment
	v.core, v.controller, v.environment = nil, nil, nil
	if controller != nil {
		comCall(controller, 24)
	}
	for _, o := range []*comObject{core, controller, environment} {
		if o != nil {
			comCall(o, 2)
		}
	}
	// Keep the loader and callback storage alive through process shutdown;
	// the runtime may still finish pending asynchronous callbacks.
	runtime.KeepAlive(v.handlers)
}

type WebView = webView
type winRect = win.Rect

//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, args ...uintptr) uintptr {
	return win.Call(d, name, args...)
}

var wide = win.Wide
var nativePointer = win.NativePointer
var user32 = win.User32
var shell32 = win.Shell32
var kernel32 = win.Kernel32

func (v *webView) Resize()           { v.resize() }
func (v *webView) Visible(show bool) { v.visible(show) }
func (v *webView) Focus()            { v.focus() }
func (v *webView) PositionChanged()  { v.positionChanged() }
func (v *webView) Close()            { v.close() }
