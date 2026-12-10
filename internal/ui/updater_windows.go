//go:build windows

package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// launchInstaller runs the downloaded setup silently and starts the new version afterwards.
func launchInstaller(setup string) error {
	installed := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Movio", "Movio.exe")
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
		CmdLine:       fmt.Sprintf("cmd /C \"\"%s\" /S & start \"\" \"%s\"\"", setup, installed),
	}
	return cmd.Start()
}
