//go:build windows

package tray

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

func TestWin32StructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("sizes below are for 64-bit Windows")
	}
	for name, c := range map[string][2]uintptr{
		"WNDCLASSEXW":     {unsafe.Sizeof(wndClassEx{}), 80},
		"MSG":             {unsafe.Sizeof(msg{}), 48},
		"NOTIFYICONDATAW": {unsafe.Sizeof(notifyIconData{}), 976},
	} {
		if c[0] != c[1] {
			t.Errorf("%s is %d bytes, Windows has %d", name, c[0], c[1])
		}
	}
}

// Creates the real tray window and icon, then takes them away again, both ways:
// by cancelling the context and by sending the window WM_CLOSE (what Quit Garret does).
func TestRunShowsAndRemovesTheIcon(t *testing.T) {
	for _, closeWindow := range []bool{false, true} {
		var quits atomic.Int32
		hwnds := make(chan uintptr, 1)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- Run(ctx, Options{
				URL: "http://127.0.0.1:1/",
				Status: func() (Status, error) {
					select { // runs on the tray thread, where cur is set
					case hwnds <- cur.hwnd:
					default:
					}
					return Status{LastEvent: time.Now().Add(-3 * time.Minute), Dropped: 1}, nil
				},
				Quit: func() { quits.Add(1) },
				Logf: t.Logf,
			})
		}()
		var hwnd uintptr
		select {
		case hwnd = <-hwnds:
		case err := <-done:
			cancel()
			if err != nil && strings.Contains(err.Error(), "Shell_NotifyIcon") {
				t.Skipf("no notification area here: %v", err)
			}
			t.Fatalf("Run ended early: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("tray did not start")
		}
		if closeWindow {
			pPostMessage.Call(hwnd, wmClose, 0, 0)
		} else {
			cancel()
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("close=%v: Run returned %v", closeWindow, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("close=%v: Run did not return", closeWindow)
		}
		cancel()
		if quits.Load() < 1 {
			t.Errorf("close=%v: Quit was not called", closeWindow)
		}
	}
}
