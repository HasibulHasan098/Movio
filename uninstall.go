package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// version is stamped at build time (-ldflags "-X main.version=...").
var version = "1.0.0"

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Movio`

var pMessageBox = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

func messageBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	x, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), flags)
	return int(r)
}

// uninstallApp is run by "Movio.exe --uninstall" (the entry Windows shows in Apps & features).
func uninstallApp() {
	const mbYesNo, mbIconQuestion, idYes = 0x4, 0x20, 6
	if messageBox("Uninstall Movio", "Remove Movio from this PC?", mbYesNo|mbIconQuestion) != idYes {
		return
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	deleteData := messageBox("Uninstall Movio", "Also delete your watchlist, history, playlists and settings?", mbYesNo|mbIconQuestion) == idYes

	// shortcuts
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		os.Remove(filepath.Join(appdata, `Microsoft\Windows\Start Menu\Programs\Movio.lnk`))
	}
	if home, err := os.UserHomeDir(); err == nil {
		os.Remove(filepath.Join(home, `Desktop\Movio.lnk`))
	}
	purgeCache()
	registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
	if deleteData {
		os.RemoveAll(dataDir())
	}
	// a running exe cannot delete itself: let a detached shell do it once we have exited
	cmd := exec.Command("cmd", "/c", "ping -n 3 127.0.0.1 >nul & rmdir /s /q \""+dir+"\"")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Start()
	messageBox("Uninstall Movio", "Movio was removed.", 0x40)
}
