// Movio setup: a single-file installer that embeds Movio.exe (built into installer/payload by build.ps1).
package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

//go:embed payload/Movio.exe
var payload []byte

var version = "1.0.0"

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Movio`

var pMessageBox = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

const (
	mbOK, mbYesNo        = 0x0, 0x4
	mbIconInfo, mbIconQ  = 0x40, 0x20
	mbIconErr            = 0x10
	idYes                = 6
)

func box(text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString("Movio Setup")
	x, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), flags)
	return int(r)
}

func ps(script string) error {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

func shortcut(lnk, target, dir string) error {
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	return ps(fmt.Sprintf("$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.WorkingDirectory='%s';$s.IconLocation='%s,0';$s.Description='Movio';$s.Save()",
		esc(lnk), esc(target), esc(dir), esc(target)))
}

func main() {
	silent := false
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/S") || strings.EqualFold(a, "--silent") {
			silent = true
		}
	}
	local := os.Getenv("LOCALAPPDATA")
	dir := filepath.Join(local, "Programs", "Movio")
	if !silent {
		if box(fmt.Sprintf("Install Movio %s?\n\nLocation:\n%s\n\nNo administrator rights needed. A Start menu and desktop shortcut will be created.", version, dir), mbYesNo|mbIconQ) != idYes {
			return
		}
	}
	// close a running copy so the file can be replaced
	exec.Command("taskkill", "/F", "/IM", "Movio.exe").Run()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		box("Could not create the install folder:\n"+err.Error(), mbIconErr)
		os.Exit(1)
	}
	exe := filepath.Join(dir, "Movio.exe")
	if err := os.WriteFile(exe, payload, 0o755); err != nil {
		box("Could not write Movio.exe:\n"+err.Error(), mbIconErr)
		os.Exit(1)
	}

	start := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Movio.lnk`)
	shortcut(start, exe, dir)
	home, _ := os.UserHomeDir()
	shortcut(filepath.Join(home, `Desktop\Movio.lnk`), exe, dir)

	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE); err == nil {
		k.SetStringValue("DisplayName", "Movio")
		k.SetStringValue("DisplayVersion", version)
		k.SetStringValue("Publisher", "Movio")
		k.SetStringValue("InstallLocation", dir)
		k.SetStringValue("DisplayIcon", exe)
		k.SetStringValue("UninstallString", `"`+exe+`" --uninstall`)
		k.SetDWordValue("NoModify", 1)
		k.SetDWordValue("NoRepair", 1)
		k.SetDWordValue("EstimatedSize", uint32(len(payload)/1024))
		k.Close()
	}

	if !silent && box("Movio is installed.\n\nStart it now?", mbYesNo|mbIconInfo) == idYes {
		exec.Command(exe).Start()
	}
}
