package main

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	registerClassEx   = user32.NewProc("RegisterClassExW")
	createWindowEx    = user32.NewProc("CreateWindowExW")
	defWindowProc     = user32.NewProc("DefWindowProcW")
	showWindow        = user32.NewProc("ShowWindow")
	getClientRect     = user32.NewProc("GetClientRect")
	loadImage         = user32.NewProc("LoadImageW")
	loadCursor        = user32.NewProc("LoadCursorW")
	getMessage        = user32.NewProc("GetMessageW")
	translateMessage  = user32.NewProc("TranslateMessage")
	dispatchMessage   = user32.NewProc("DispatchMessageW")
	postQuitMessage   = user32.NewProc("PostQuitMessage")
	postThreadMessage = user32.NewProc("PostThreadMessageW")
	getSystemMetrics  = user32.NewProc("GetSystemMetrics")
	getDpiForSystem   = user32.NewProc("GetDpiForSystem")
)

const (
	wmDestroy  = 0x0002
	wmMove     = 0x0003
	wmSize     = 0x0005
	wmSetFocus = 0x0007
	wmApp      = 0x8000

	wsPopup            = 0x80000000
	wsOverlappedWindow = 0x00CF0000
	swShow             = 5

	imageIcon     = 1
	iconResource  = 1 // see packaging/windows.rc
	cursorArrow   = 32512
	colorWindow   = 5
	smCXScreen    = 0
	smCYScreen    = 1
	smCXIcon      = 11
	smCXSmallIcon = 49
)

type windowMessage struct {
	hwnd           uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type windowClass struct {
	size, style          uint32
	proc                 uintptr
	classExtra, wndExtra int32
	instance             windows.Handle
	icon, cursor, brush  uintptr
	menuName, className  *uint16
	smallIcon            uintptr
}

// pumpMessage handles the thread's next message; it returns false at the end.
// Messages posted to the thread itself go to onThread.
func pumpMessage(onThread func()) bool {
	var m windowMessage
	r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
	if int32(r) <= 0 {
		return false
	}
	if m.hwnd == 0 && m.id == wmApp && onThread != nil {
		onThread()
		return true
	}
	translateMessage.Call(uintptr(unsafe.Pointer(&m)))
	dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	return true
}

func fatal(text string) {
	windows.MessageBox(0, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr(appTitle), windows.MB_ICONERROR)
	os.Exit(1)
}

// windowSize scales the window to the display's DPI and keeps it on the screen.
func windowSize(width, height uintptr) (w, h, x, y uintptr) {
	if getDpiForSystem.Find() == nil {
		if dpi, _, _ := getDpiForSystem.Call(); dpi > 0 {
			width, height = width*dpi/96, height*dpi/96
		}
	}
	screenW, _, _ := getSystemMetrics.Call(smCXScreen)
	screenH, _, _ := getSystemMetrics.Call(smCYScreen)
	w, h = min(width, screenW*9/10), min(height, screenH*9/10)
	return w, h, (screenW - w) / 2, (screenH - h) / 2
}

func runWindow(url string) {
	dll, err := findRuntime()
	if err != nil {
		fatal("Microsoft Edge WebView2 Runtime is required. Install it from:\nhttps://go.microsoft.com/fwlink/p/?LinkId=2124703")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		fatal(err.Error())
	}

	var view *webView // nil until the browser is ready
	var instance windows.Handle
	windows.GetModuleHandleEx(0, nil, &instance)
	icon := func(metric uintptr) uintptr {
		size, _, _ := getSystemMetrics.Call(metric)
		h, _, _ := loadImage.Call(uintptr(instance), iconResource, imageIcon, size, size, 0)
		return h
	}
	cursor, _, _ := loadCursor.Call(0, cursorArrow)
	class := windowClass{
		instance: instance, icon: icon(smCXIcon), smallIcon: icon(smCXSmallIcon),
		cursor: cursor, brush: colorWindow + 1,
		className: windows.StringToUTF16Ptr("InstaDownloader"),
		proc: windows.NewCallback(func(hwnd, id, wparam, lparam uintptr) uintptr {
			switch {
			case id == wmDestroy:
				postQuitMessage.Call(0)
				return 0
			case view == nil:
			case id == wmSize:
				view.resize()
			case id == wmMove:
				view.parentMoved()
			case id == wmSetFocus:
				view.focus()
			}
			r, _, _ := defWindowProc.Call(hwnd, id, wparam, lparam)
			return r
		}),
	}
	class.size = uint32(unsafe.Sizeof(class))
	registerClassEx.Call(uintptr(unsafe.Pointer(&class)))
	w, h, x, y := windowSize(1020, 900)
	hwnd, _, err := createWindowEx.Call(0, uintptr(unsafe.Pointer(class.className)), utf16Arg(appTitle),
		wsOverlappedWindow, x, y, w, h, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		fatal(fmt.Sprint("The window could not be created: ", err))
	}
	showWindow.Call(hwnd, swShow)

	view, err = newWebView(hwnd, filepath.Join(cache, "InstaDownloader"), dll, nil)
	if err == nil {
		err = view.navigate(url)
	}
	if err != nil {
		fatal(err.Error())
	}
	view.focus()
	for pumpMessage(nil) {
	}
}

// runHidden opens url in an invisible browser with an empty profile.
func runHidden(url, script string, nav <-chan string, onMessage func(string)) {
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dll, err := findRuntime()
	if err != nil {
		fail(err)
	}
	hwnd, _, err := createWindowEx.Call(0, utf16Arg("STATIC"), 0, wsPopup, 0, 0, 1300, 1400, 0, 0, 0, 0)
	if hwnd == 0 {
		fail(err)
	}
	view, err := newWebView(hwnd, os.Getenv(fetchDirEnv), dll, onMessage)
	if err != nil {
		fail(err)
	}
	if err := view.addScript(script); err != nil {
		fail(err)
	}
	if err := view.navigate(url); err != nil {
		fail(err)
	}

	thread := windows.GetCurrentThreadId()
	next := make(chan string, 1)
	go func() {
		for url := range nav {
			next <- url
			postThreadMessage.Call(uintptr(thread), wmApp, 0, 0)
		}
	}()
	for pumpMessage(func() { view.navigate(<-next) }) {
	}
}

func downloadsDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
}
