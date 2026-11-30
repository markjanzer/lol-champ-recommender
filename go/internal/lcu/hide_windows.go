//go:build windows

package lcu

import (
	"os/exec"
	"syscall"
)

// hideWindow stops PowerShell flashing a console window on every lookup.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
