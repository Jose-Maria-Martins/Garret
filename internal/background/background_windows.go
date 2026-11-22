//go:build windows

package background

import (
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/Jose-Maria-Martins/Garret/internal/tray"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
	processQueryLimited   = 0x1000
)

// Start runs `exe serve --tray` with no window and no console, detached from this process,
// with output going to log, and returns at once.
func Start(exe string, log *os.File) error {
	cmd := exec.Command(exe, "serve", "--tray")
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess | createNewProcessGroup}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

var queryImageName = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

func imageName(pid int) (string, error) {
	h, err := syscall.OpenProcess(processQueryLimited, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, err := queryImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", err
	}
	return syscall.UTF16ToString(buf[:n]), nil
}

// SystemProc looks at and ends real processes. It asks the tray window to quit first.
func SystemProc() Proc {
	return Proc{Image: imageName, Kill: killPID, Quit: tray.PostQuit, Timeout: 8 * time.Second}
}
