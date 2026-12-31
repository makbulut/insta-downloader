package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// This file talks to Microsoft's WebView2 runtime, which is a set of COM
// objects: a pointer to a table of methods, called by their position in it.
// The positions are those of WebView2.idl in Microsoft's SDK.

type comObject struct{ methods *[64]uintptr }

const (
	comAddRef = 1

	envCreateController = 3

	controllerPutIsVisible   = 4
	controllerPutBounds      = 6
	controllerMoveFocus      = 12
	controllerParentMoved    = 23
	controllerGetCoreWebView = 25

	viewNavigate          = 5
	viewAddDocumentScript = 27
	viewAddWebMessage     = 34

	messageTryGetString = 5
)

func (o *comObject) call(method int, args ...uintptr) error {
	all := append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	hr, _, _ := syscall.SyscallN(o.methods[method], all...)
	runtime.KeepAlive(o)
	if int32(hr) < 0 {
		return fmt.Errorf("WebView2 error 0x%08x", uint32(hr))
	}
	return nil
}

// comHandler is a COM object of ours that WebView2 calls back.
type comHandler struct {
	methods *[4]uintptr
	iid     windows.GUID
	invoke  func(a, b *comObject)
}

var (
	iidUnknown           = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidEnvironmentDone   = guid("{4E8A3389-C9D8-4BD2-B6B5-124FEE6CC14D}")
	iidControllerDone    = guid("{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}")
	iidWebMessageHandler = guid("{57213F19-00E6-49FA-8E07-898EA01ECBD2}")

	handlerMethods = [4]uintptr{
		windows.NewCallback(func(h *comHandler, iid *windows.GUID, out **comHandler) uintptr {
			if *iid != iidUnknown && *iid != h.iid {
				*out = nil
				return uintptr(windows.E_NOINTERFACE)
			}
			*out = h
			return 0
		}),
		// Handlers live as long as the process, so references aren't counted.
		windows.NewCallback(func(h *comHandler) uintptr { return 1 }),
		windows.NewCallback(func(h *comHandler) uintptr { return 1 }),
		windows.NewCallback(func(h *comHandler, a, b *comObject) uintptr {
			h.invoke(a, b)
			return 0
		}),
	}
	liveHandlers []*comHandler // keeps them from being garbage collected
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

func newHandler(iid windows.GUID, invoke func(a, b *comObject)) uintptr {
	h := &comHandler{&handlerMethods, iid, invoke}
	liveHandlers = append(liveHandlers, h)
	return uintptr(unsafe.Pointer(h))
}

func utf16Arg(s string) uintptr {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p = new(uint16)
	}
	return uintptr(unsafe.Pointer(p))
}

// findRuntime returns the DLL of the installed WebView2 runtime.
func findRuntime() (string, error) {
	const key = `SOFTWARE\Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	arch := map[string]string{"amd64": "x64", "arm64": "arm64", "386": "x86"}[runtime.GOARCH]
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, key, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			continue
		}
		dir, _, err := k.GetStringValue("EBWebView")
		k.Close()
		if err != nil || !filepath.IsAbs(dir) {
			continue
		}
		dll := filepath.Join(dir, "EBWebView", arch, "EmbeddedBrowserWebView.dll")
		if _, err := windows.GetFileAttributes(windows.StringToUTF16Ptr(dll)); err == nil {
			return dll, nil
		}
	}
	return "", errors.New("the WebView2 runtime is not installed")
}

type webView struct {
	hwnd             uintptr
	controller, view *comObject
}

// newWebView fills the window with a browser that keeps its profile in dataDir.
// It runs the thread's message loop until the browser is ready.
func newWebView(hwnd uintptr, dataDir, dll string, onMessage func(string)) (*webView, error) {
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	lib, err := windows.LoadLibraryEx(dll, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	if err != nil {
		return nil, err
	}
	create, err := windows.GetProcAddress(lib, "CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		return nil, err
	}

	w := &webView{hwnd: hwnd}
	var failure error
	done := false
	fail := func(err error) { failure, done = err, true }
	// The first argument of both handlers is an HRESULT, not an object.
	result := func(hr *comObject) error {
		if code := int32(uintptr(unsafe.Pointer(hr))); code < 0 {
			return fmt.Errorf("WebView2 error 0x%08x", uint32(code))
		}
		return nil
	}
	controllerDone := newHandler(iidControllerDone, func(hr, controller *comObject) {
		if err := result(hr); err != nil {
			fail(err)
			return
		}
		controller.call(comAddRef)
		w.controller = controller
		fail(controller.call(controllerGetCoreWebView, uintptr(unsafe.Pointer(&w.view))))
	})
	environmentDone := newHandler(iidEnvironmentDone, func(hr, env *comObject) {
		if err := result(hr); err != nil {
			fail(err)
			return
		}
		env.call(comAddRef)
		if err := env.call(envCreateController, hwnd, controllerDone); err != nil {
			fail(err)
		}
	})
	// Arguments: check for a running instance, installed runtime, profile, options.
	hr, _, _ := syscall.SyscallN(create, 1, 0, utf16Arg(dataDir), 0, environmentDone)
	if int32(hr) < 0 {
		return nil, fmt.Errorf("WebView2 error 0x%08x", uint32(hr))
	}
	for !done && pumpMessage(nil) {
	}
	if failure != nil {
		return nil, failure
	}
	if w.view == nil {
		return nil, errors.New("WebView2 did not start")
	}

	if onMessage != nil {
		var token int64
		handler := newHandler(iidWebMessageHandler, func(_, args *comObject) {
			var text *uint16
			if args.call(messageTryGetString, uintptr(unsafe.Pointer(&text))) == nil && text != nil {
				message := windows.UTF16PtrToString(text)
				windows.CoTaskMemFree(unsafe.Pointer(text))
				onMessage(message)
			}
		})
		if err := w.view.call(viewAddWebMessage, handler, uintptr(unsafe.Pointer(&token))); err != nil {
			return nil, err
		}
	}
	w.resize()
	return w, w.controller.call(controllerPutIsVisible, 1)
}

func (w *webView) resize() {
	var r windows.Rect
	getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	// 64-bit Windows passes a 16-byte struct by reference.
	w.controller.call(controllerPutBounds, uintptr(unsafe.Pointer(&r)))
}

func (w *webView) navigate(url string) error { return w.view.call(viewNavigate, utf16Arg(url)) }

// addScript runs the script at the start of every page opened from now on.
func (w *webView) addScript(script string) error {
	return w.view.call(viewAddDocumentScript, utf16Arg(script), 0)
}

func (w *webView) focus()       { w.controller.call(controllerMoveFocus, 0) }
func (w *webView) parentMoved() { w.controller.call(controllerParentMoved) }
