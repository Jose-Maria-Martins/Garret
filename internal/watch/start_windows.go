//go:build windows

package watch

import (
	"syscall"
	"time"
)

const (
	bufSize          = 64 * 1024 // the largest size that also works for network folders
	errNotifyEnumDir = syscall.Errno(1022)
	notifyMask       = syscall.FILE_NOTIFY_CHANGE_FILE_NAME | syscall.FILE_NOTIFY_CHANGE_DIR_NAME |
		syscall.FILE_NOTIFY_CHANGE_LAST_WRITE | syscall.FILE_NOTIFY_CHANGE_SIZE
)

var cancelIoEx = syscall.NewLazyDLL("kernel32.dll").NewProc("CancelIoEx")

// startRoot opens root once and reads changes for the whole tree with
// ReadDirectoryChanges in its own goroutine. The returned stop cancels the
// pending read, waits for the goroutine and closes the handle.
func startRoot(root string, out func(RawEvent)) (func(), error) {
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.FILE_LIST_DIRECTORY,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, err
	}
	stopped := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, bufSize)
		for {
			select {
			case <-stopped:
				return
			default:
			}
			var n uint32
			err := syscall.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), true, notifyMask, &n, nil, 0)
			select {
			case <-stopped:
				return
			default:
			}
			switch {
			case err == errNotifyEnumDir || (err == nil && n == 0):
				out(RawEvent{Root: root, Overflow: true})
			case err != nil:
				return // the folder went away or the handle broke
			default:
				for _, ev := range parseNotify(root, buf[:n]) {
					out(ev)
				}
			}
		}
	}()
	return func() {
		close(stopped)
		// A cancel sent before the goroutine reaches the read is lost, so repeat it.
		for {
			select {
			case <-done:
				syscall.CloseHandle(h)
				return
			default:
			}
			cancelIoEx.Call(uintptr(h), 0)
			select {
			case <-done:
			case <-time.After(50 * time.Millisecond):
			}
		}
	}, nil
}
