//go:build windows

package autostart

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideWindow stops powershell.exe from opening a console window when the caller has none,
// as in the recorder that runs without a window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
