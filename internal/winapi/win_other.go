//go:build !windows

// Package winapi: the window calls Movio needs on Windows. Everywhere else they do nothing; the platform's own
// window handles fullscreen, the icon and focus.
package winapi

import "image"

const (
	CursorArrow   = 32512
	CursorSizeWE  = 32644
	CursorSizeNS  = 32645
	CursorSizeNW  = 32642
	CursorSizeAll = 32646
	CursorHand    = 32649
	CursorSizeNE  = 32643
)

type noProc struct{}

func (noProc) Call(a ...uintptr) (uintptr, uintptr, error) { return 0, 0, nil }

var PSetWindowPos noProc

func CreateVideoChild(parent uintptr) uintptr       { return 1 }
func MoveChild(h uintptr, x, y, w, hh int)          {}
func DestroyChild(h uintptr)                        {}
func SetWindowIcon(hwnd uintptr)                    {}
func SetChildVisible(h uintptr, show bool)          {}
func TrimMemory()                                   {}
func CursorClient(hwnd uintptr) (image.Point, bool) { return image.Point{}, false }
func LeftButtonDown() bool                          { return false }
func LeftButtonPoll() (held, pressed bool)          { return false, false }
func LeftDownNow() bool                             { return false }
func IsForeground(hwnd uintptr) bool                { return true }
func FocusWindow(hwnd uintptr)                      {}
func SetFullscreen(hwnd uintptr, want bool)         {}
func SetMaximized(hwnd uintptr, want bool)          {}
func EnableEfficiencyMode()                         {}
func PlaybackPower(on bool)                         {}
func PipPlace(hwnd uintptr, margin int)             {}
func PipSave(hwnd uintptr)                          {}
func PipRestore(hwnd uintptr) (w, h int)            { return 0, 0 }
func Dpi(hwnd uintptr) int                          { return 96 }
func DragWindow(hwnd uintptr, ht int)               {}
func CursorScreen() image.Point                     { return image.Point{} }
func WindowOrigin(hwnd uintptr) image.Point         { return image.Point{} }
func MoveWindowTo(hwnd uintptr, x, y int)           {}
func SetChildCursor(child uintptr, kind int)        {}
func CursorOver(hwnd uintptr) bool                  { return false }
func SetVideoInput(child uintptr, on bool)          {}
func SetMaximizeBox(hwnd uintptr, on bool)          {}
