//go:build windows

package background

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Jose-Maria-Martins/Garret/internal/tray"
	"github.com/Jose-Maria-Martins/Garret/internal/wmi"
)

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
	processQueryLimited   = 0x1000
	createNoWindow        = 0x08000000

	appModelErrorNoPackage = 15700 // GetCurrentPackageFullName: this process has no package
)

var getCurrentPackageFullName = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")

// inPackage reports whether this process runs inside an MSIX package, as the Claude
// desktop app and everything it starts do.
func inPackage() bool {
	var n uint32
	r, _, _ := getCurrentPackageFullName.Call(uintptr(unsafe.Pointer(&n)), 0)
	return r != appModelErrorNoPackage
}

// startViaWMI starts `serve --background` as a child of the WMI service, outside the
// package container. That process is not packaged, so it takes the normal route below
// and starts the recorder with its output going to the log.
func startViaWMI(exe string) error {
	cmd := exec.Command("powershell.exe", wmi.Args(wmi.CreateProcess(`"`+exe+`" serve --background`, filepath.Dir(exe)))...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Start runs `exe serve --tray` with no window and no console, detached from this process,
// with output going to log, and returns at once. Inside an MSIX package the process would
// stay in the package container, so it is started through WMI instead (without the log).
func Start(exe string, log *os.File) error {
	if inPackage() {
		return startViaWMI(exe)
	}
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
