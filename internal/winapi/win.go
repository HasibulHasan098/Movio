//go:build windows

// Package winapi wraps the Win32 calls Movio needs: the native video child window, fullscreen, window icon, efficiency mode.
package winapi

import (
	"fmt"
	"image"
	"movio/assets"
	"movio/internal/util"
	"runtime"
	"runtime/debug"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	pCreateWindowEx = user32.NewProc("CreateWindowExW")
	pMoveWindow     = user32.NewProc("MoveWindow")
	pShowWindow     = user32.NewProc("ShowWindow")
	pDestroyWindow  = user32.NewProc("DestroyWindow")
)

const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsClipSiblings = 0x04000000
	wsClipChildren = 0x02000000
)

var (
	pPeekMessage     = user32.NewProc("PeekMessageW")
	pTranslateMsg    = user32.NewProc("TranslateMessage")
	pDispatchMessage = user32.NewProc("DispatchMessageW")
	vthreadOnce      sync.Once
	vch              = make(chan func(), 64)
)

// The video child window lives on its own OS thread with a message pump, so the
// Gio UI thread never blocks on cross-thread window messages.
func videoThread() {
	vthreadOnce.Do(func() {
		go func() {
			runtime.LockOSThread()
			var msg [48]byte
			for {
				for {
					r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1)
					if r == 0 {
						break
					}
					pTranslateMsg.Call(uintptr(unsafe.Pointer(&msg[0])))
					pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
				}
				select {
				case f := <-vch:
					f()
				case <-time.After(8 * time.Millisecond):
				}
			}
		}()
	})
}

// createVideoChild makes a plain child window that libmpv renders into (wid).
// Must not be called from the UI thread's frame handler (it blocks until created).
func CreateVideoChild(parent uintptr) uintptr {
	videoThread()
	res := make(chan uintptr, 1)
	vch <- func() {
		cls, _ := syscall.UTF16PtrFromString("STATIC")
		h, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), 0,
			wsChild|wsVisible|wsClipSiblings|wsClipChildren, 0, 0, 16, 16, parent, 0, 0, 0)
		res <- h
	}
	return <-res
}

func MoveChild(h uintptr, x, y, w, hh int) {
	select {
	case vch <- func() { pMoveWindow.Call(h, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), 1) }:
	default:
	}
}

func DestroyChild(h uintptr) {
	go func() { vch <- func() { pDestroyWindow.Call(h) } }()
}

var icoBytes = assets.IcoBytes

var (
	pCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	pSendMessage              = user32.NewProc("SendMessageW")
)

// setWindowIcon gives the window/taskbar the fox icon (PNG entries from the embedded .ico).
func SetWindowIcon(hwnd uintptr) {
	if len(icoBytes) < 22 {
		return
	}
	n := int(icoBytes[4]) | int(icoBytes[5])<<8
	pick := func(want int) uintptr {
		for i := 0; i < n; i++ {
			e := icoBytes[6+16*i:]
			w := int(e[0])
			if w == 0 {
				w = 256
			}
			if w != want {
				continue
			}
			size := int(e[8]) | int(e[9])<<8 | int(e[10])<<16 | int(e[11])<<24
			off := int(e[12]) | int(e[13])<<8 | int(e[14])<<16 | int(e[15])<<24
			if off+size > len(icoBytes) {
				return 0
			}
			h, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&icoBytes[off])), uintptr(size), 1, 0x00030000, uintptr(want), uintptr(want), 0)
			return h
		}
		return 0
	}
	if h := pick(32); h != 0 {
		pSendMessage.Call(hwnd, 0x80, 0, h) // WM_SETICON, ICON_SMALL
	}
	if h := pick(64); h != 0 {
		pSendMessage.Call(hwnd, 0x80, 1, h) // ICON_BIG
	}
}

func SetChildVisible(h uintptr, show bool) {
	if h == 0 {
		return
	}
	go func() {
		vch <- func() {
			c := uintptr(0)
			if show {
				c = 5
			}
			pShowWindow.Call(h, c)
		}
	}()
}

var (
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	pSetProcessWorkingSet = kernel32.NewProc("SetProcessWorkingSetSize")
	pGetCurrentProcess    = kernel32.NewProc("GetCurrentProcess")
)

// trimMemory returns freed heap pages to the OS and shrinks the working set.
func TrimMemory() {
	debug.FreeOSMemory()
	h, _, _ := pGetCurrentProcess.Call()
	pSetProcessWorkingSet.Call(h, ^uintptr(0), ^uintptr(0))
}

var (
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pScreenToClient      = user32.NewProc("ScreenToClient")
	pGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pSetFocus            = user32.NewProc("SetFocus")
)

// cursorClient returns the mouse position in window-client pixels (the video child swallows
// Gio's own pointer events, so activity is polled from the OS).
func CursorClient(hwnd uintptr) (image.Point, bool) {
	if hwnd == 0 {
		return image.Point{}, false
	}
	var pt struct{ X, Y int32 }
	if r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return image.Point{}, false
	}
	pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	return image.Pt(int(pt.X), int(pt.Y)), true
}

func LeftButtonDown() bool {
	r, _, _ := pGetAsyncKeyState.Call(0x01)
	return r&0x8000 != 0
}

// LeftButtonPoll reports whether the left button is held now and whether it was pressed at any moment since the
// previous call. The second flag catches quick clicks that start and end between two polls, which otherwise needed
// a second try.
func LeftButtonPoll() (held, pressed bool) {
	r, _, _ := pGetAsyncKeyState.Call(0x01)
	return r&0x8000 != 0, r&0x0001 != 0
}

// LeftDownNow reports whether the left button is held right now.
func LeftDownNow() bool {
	r, _, _ := pGetAsyncKeyState.Call(0x01)
	return r&0x8000 != 0
}

func IsForeground(hwnd uintptr) bool {
	r, _, _ := pGetForegroundWindow.Call()
	return r == hwnd
}

func FocusWindow(hwnd uintptr) { pSetFocus.Call(hwnd) }

var (
	pGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	pSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	pGetWindowLongPtr   = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr   = user32.NewProc("SetWindowLongPtrW")
	pMonitorFromWindow  = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	fsSavedStyle        uintptr
	fsPlacement         [44]byte
	fsActive            bool
)

const (
	gwlStyle        = ^uintptr(15) // -16
	wsPopup         = 0x80000000
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	swpNoMove       = 0x0002
	swpNoSize       = 0x0001
	swpNoZOrder     = 0x0004
	swpNoOwnerZ     = 0x0200
)

func enterFullscreen(hwnd uintptr) {
	if hwnd == 0 || fsActive {
		return
	}
	fsPlacement = [44]byte{}
	*(*uint32)(unsafe.Pointer(&fsPlacement[0])) = 44
	pGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&fsPlacement[0])))
	fsSavedStyle, _, _ = pGetWindowLongPtr.Call(hwnd, gwlStyle)
	mon, _, _ := pMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	var mi [40]byte
	*(*uint32)(unsafe.Pointer(&mi[0])) = 40
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi[0])))
	l, t := int32(*(*int32)(unsafe.Pointer(&mi[4]))), int32(*(*int32)(unsafe.Pointer(&mi[8])))
	r, b := int32(*(*int32)(unsafe.Pointer(&mi[12]))), int32(*(*int32)(unsafe.Pointer(&mi[16])))
	pSetWindowLongPtr.Call(hwnd, gwlStyle, wsPopup|wsVisible)
	rr, _, e := PSetWindowPos.Call(hwnd, ^uintptr(0), uintptr(l), uintptr(t), uintptr(r-l), uintptr(b-t), swpFrameChanged|swpShowWindow|swpNoOwnerZ)
	util.Dbg(fmt.Sprintf("enterFS mon=%d,%d,%d,%d setpos=%d err=%v", l, t, r, b, rr, e))
	fsActive = true
}

func exitFullscreen(hwnd uintptr) {
	if hwnd == 0 || !fsActive {
		return
	}
	pSetWindowLongPtr.Call(hwnd, gwlStyle, fsSavedStyle)
	pSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&fsPlacement[0])))
	PSetWindowPos.Call(hwnd, ^uintptr(1), 0, 0, 0, 0, swpNoMove|swpNoSize|swpFrameChanged|swpShowWindow|swpNoOwnerZ) // HWND_NOTOPMOST
	fsActive = false
}

var pGetWindowRect = user32.NewProc("GetWindowRect")

func windowRect(hwnd uintptr) [4]int32 {
	var r [4]int32
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0])))
	return r
}

var (
	fsMu   sync.Mutex
	fsWant bool
)

// setFullscreen records the wanted state and applies it on a worker goroutine, serialised, so
// rapid toggles can never race or run inside the UI frame.
func SetFullscreen(hwnd uintptr, want bool) {
	fsMu.Lock()
	fsWant = want
	fsMu.Unlock()
	go func() {
		fsMu.Lock()
		defer fsMu.Unlock()
		switch {
		case fsWant && !fsActive:
			enterFullscreen(hwnd)
		case !fsWant && fsActive:
			exitFullscreen(hwnd)
		}
	}()
}

// ---- maximize to the work area (taskbar stays visible) ----
var (
	maxMu     sync.Mutex
	maxActive bool
	maxSaved  [4]int32
)

func SetMaximized(hwnd uintptr, want bool) {
	go func() {
		maxMu.Lock()
		defer maxMu.Unlock()
		if hwnd == 0 || fsActive {
			return
		}
		switch {
		case want && !maxActive:
			maxSaved = windowRect(hwnd)
			mon, _, _ := pMonitorFromWindow.Call(hwnd, 2)
			var mi [40]byte
			*(*uint32)(unsafe.Pointer(&mi[0])) = 40
			pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi[0])))
			l, t := *(*int32)(unsafe.Pointer(&mi[20])), *(*int32)(unsafe.Pointer(&mi[24]))
			r, b := *(*int32)(unsafe.Pointer(&mi[28])), *(*int32)(unsafe.Pointer(&mi[32]))
			PSetWindowPos.Call(hwnd, 0, uintptr(l), uintptr(t), uintptr(r-l), uintptr(b-t), swpShowWindow|swpNoZOrder|swpNoOwnerZ)
			maxActive = true
		case !want && maxActive:
			s := maxSaved
			PSetWindowPos.Call(hwnd, 0, uintptr(s[0]), uintptr(s[1]), uintptr(s[2]-s[0]), uintptr(s[3]-s[1]), swpShowWindow|swpNoZOrder|swpNoOwnerZ)
			maxActive = false
		}
	}()
}

// PlaybackPower lifts the Windows "Efficiency mode" while a video plays (and puts it back afterwards). EcoQoS
// power throttling plus BELOW_NORMAL priority make decode and the UI feel laggy during playback on laptops,
// so playback runs at normal power and is throttled again only once the player closes.
func PlaybackPower(on bool) {
	k := syscall.NewLazyDLL("kernel32.dll")
	h, _, _ := k.NewProc("GetCurrentProcess").Call()
	if on {
		k.NewProc("SetProcessInformation").Call(h, 4, uintptr(unsafe.Pointer(&struct{ Version, ControlMask, StateMask uint32 }{1, 0, 0})), 12) // stop power throttling
		k.NewProc("SetPriorityClass").Call(h, 0x20)                                                                                      // NORMAL_PRIORITY_CLASS
	} else {
		k.NewProc("SetProcessInformation").Call(h, 4, uintptr(unsafe.Pointer(&struct{ Version, ControlMask, StateMask uint32 }{1, 1, 1})), 12)
		k.NewProc("SetPriorityClass").Call(h, 0x4000) // BELOW_NORMAL_PRIORITY_CLASS
	}
}

// enableEfficiencyMode turns on Windows "Efficiency mode" for this process: EcoQoS (power throttling,
// efficient cores / lower clocks) plus a slightly lower priority class. Documented in Microsoft's
// "Quality of Service" and PROCESS_POWER_THROTTLING_STATE pages (Windows 11; harmless on Windows 10).
// Audible processes are promoted automatically by the system, so playback audio is not starved.
func EnableEfficiencyMode() {
	k := syscall.NewLazyDLL("kernel32.dll")
	h, _, _ := k.NewProc("GetCurrentProcess").Call()
	state := struct{ Version, ControlMask, StateMask uint32 }{1, 1, 1}                                   // CURRENT_VERSION, EXECUTION_SPEED
	k.NewProc("SetProcessInformation").Call(h, 4, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state)) // 4 = ProcessPowerThrottling
	k.NewProc("SetPriorityClass").Call(h, 0x4000)                                                        // BELOW_NORMAL_PRIORITY_CLASS
}

var (
	PSetWindowPos = user32.NewProc("SetWindowPos")
)

// ---- picture-in-picture: a small window that stays on top of other apps ----
var pipSaved [4]int32

// PipPlace puts the (already shrunk) window into the bottom-right corner of its screen above every other window
// (HWND_TOPMOST), without changing its size. It returns the window's dpi.
func PipPlace(hwnd uintptr, margin int) {
	rc := windowRect(hwnd)
	w, h := int(rc[2]-rc[0]), int(rc[3]-rc[1])
	mon, _, _ := pMonitorFromWindow.Call(hwnd, 2)
	var mi [40]byte
	*(*uint32)(unsafe.Pointer(&mi[0])) = 40
	pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi[0])))
	r, b := int(*(*int32)(unsafe.Pointer(&mi[28]))), int(*(*int32)(unsafe.Pointer(&mi[32]))) // work area right, bottom
	PSetWindowPos.Call(hwnd, ^uintptr(0), uintptr(r-w-margin), uintptr(b-h-margin), 0, 0, swpNoSize|swpShowWindow|swpNoOwnerZ)
}

// PipSave remembers where the window is; PipRestore puts it back (not topmost any more) and tells the size in pixels.
func PipSave(hwnd uintptr) { pipSaved = windowRect(hwnd) }

func PipRestore(hwnd uintptr) (w, h int) {
	s := pipSaved
	PSetWindowPos.Call(hwnd, ^uintptr(1), uintptr(s[0]), uintptr(s[1]), 0, 0, swpNoSize|swpShowWindow|swpNoOwnerZ) // HWND_NOTOPMOST
	return int(s[2] - s[0]), int(s[3] - s[1])
}

// Dpi is the window's dpi (96 = 100%).
func Dpi(hwnd uintptr) int {
	d, _, _ := pGetDpiForWindow.Call(hwnd)
	if d == 0 {
		return 96
	}
	return int(d)
}

var (
	pGetDpiForWindow = user32.NewProc("GetDpiForWindow")
	pReleaseCapture  = user32.NewProc("ReleaseCapture")
)

// DragWindow starts the system's move (ht 2 = caption) or resize (ht 10..17 = an edge or corner) loop, as if the
// mouse had been pressed on the window frame. It blocks until the user lets go, so it runs on its own goroutine.
func DragWindow(hwnd uintptr, ht int) {
	go func() {
		pReleaseCapture.Call()
		pSendMessage.Call(hwnd, 0x00A1, uintptr(ht), 0) // WM_NCLBUTTONDOWN
	}()
}

// CursorScreen is the mouse position in screen coordinates.
func CursorScreen() image.Point {
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return image.Pt(int(pt.X), int(pt.Y))
}

// WindowOrigin is the top-left corner of the window in screen coordinates.
func WindowOrigin(hwnd uintptr) image.Point {
	r := windowRect(hwnd)
	return image.Pt(int(r[0]), int(r[1]))
}

// MoveWindowTo moves the window without waiting for it (safe to call inside a frame).
func MoveWindowTo(hwnd uintptr, x, y int) {
	PSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|0x0010|0x4000) // NOACTIVATE | ASYNCWINDOWPOS
}

var (
	pLoadCursor      = user32.NewProc("LoadCursorW")
	pSetClassLongPtr = user32.NewProc("SetClassLongPtrW")
)

// Cursor kinds for SetChildCursor (Windows IDC_* ids).
const (
	CursorArrow   = 32512
	CursorSizeWE  = 32644
	CursorSizeNS  = 32645
	CursorSizeNW  = 32642 // north-west / south-east diagonal
	CursorSizeAll = 32646
	CursorHand    = 32649
)

// SetChildCursor changes the mouse cursor shown over the video surface (the child window decides the cursor there,
// so it cannot be changed from the interface layer).
func SetChildCursor(child uintptr, kind int) {
	if child == 0 {
		return
	}
	h, _, _ := pLoadCursor.Call(0, uintptr(kind))
	if h != 0 {
		pSetClassLongPtr.Call(child, ^uintptr(11), h) // GCLP_HCURSOR (-12)
	}
}

var (
	pWindowFromPoint = user32.NewProc("WindowFromPoint")
	pGetAncestor     = user32.NewProc("GetAncestor")
)

// CursorOver reports whether the mouse is over this window or one of its children (even when another app is the
// active one, which is the normal case for the small always-on-top window).
func CursorOver(hwnd uintptr) bool {
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	h, _, _ := pWindowFromPoint.Call(uintptr(*(*int64)(unsafe.Pointer(&pt))))
	if h == 0 {
		return false
	}
	root, _, _ := pGetAncestor.Call(h, 2) // GA_ROOT
	return root == hwnd || h == hwnd
}

const CursorSizeNE = 32643

var (
	pEnableWindow     = user32.NewProc("EnableWindow")
	pEnumChildWindows = user32.NewProc("EnumChildWindows")
	enumCB            = syscall.NewCallback(func(h, lp uintptr) uintptr {
		pEnableWindow.Call(h, lp)
		return 1
	})
)

// SetVideoInput lets the video surface (and the mpv window inside it) take mouse input, or not. A disabled window
// is skipped when Windows looks for the window under the pointer, so the main window gets the mouse instead: that
// is what lets it use its own frame in the small window, with the system's resize cursors and drag handling.
func SetVideoInput(child uintptr, on bool) {
	if child == 0 {
		return
	}
	v := uintptr(0)
	if on {
		v = 1
	}
	vch <- func() {
		pEnumChildWindows.Call(child, enumCB, v)
		pEnableWindow.Call(child, v)
	}
}

// SetMaximizeBox adds or removes the maximize button style, so a double click on the move area of the small window
// does not maximize it.
func SetMaximizeBox(hwnd uintptr, on bool) {
	st, _, _ := pGetWindowLongPtr.Call(hwnd, gwlStyle)
	if on {
		st |= 0x00010000
	} else {
		st &^= 0x00010000
	}
	pSetWindowLongPtr.Call(hwnd, gwlStyle, st)
}
