//go:build windows

package tray

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

//go:embed garret.ico
var iconFile []byte

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx        = user32.NewProc("RegisterClassExW")
	pUnregisterClass        = user32.NewProc("UnregisterClassW")
	pCreateWindowEx         = user32.NewProc("CreateWindowExW")
	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pDefWindowProc          = user32.NewProc("DefWindowProcW")
	pGetMessage             = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessage        = user32.NewProc("DispatchMessageW")
	pPostMessage            = user32.NewProc("PostMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pRegisterWindowMessage  = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenu             = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem     = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pGetCursorPos           = user32.NewProc("GetCursorPos")
	pGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	pCreateIconFromResource = user32.NewProc("CreateIconFromResourceEx")
	pDestroyIcon            = user32.NewProc("DestroyIcon")
	pLoadIcon               = user32.NewProc("LoadIconW")
	pSetTimer               = user32.NewProc("SetTimer")
	pKillTimer              = user32.NewProc("KillTimer")
	pSetProcessDPIAware     = user32.NewProc("SetProcessDPIAware")
	pShellNotifyIcon        = shell32.NewProc("Shell_NotifyIconW")
	pShellExecute           = shell32.NewProc("ShellExecuteW")
	pGetModuleHandle        = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmTimer       = 0x0113
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmApp         = 0x8000
	ninKeySelect  = 0x0401
	wmTrayIcon    = wmApp + 1

	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nimSetVersion = 4
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifShowTip    = 0x80
	notifyVersion = 4

	mfString    = 0x0000
	mfChecked   = 0x0008
	mfSeparator = 0x0800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	smCxSmIcon     = 49
	smCySmIcon     = 50
	idiApplication = 32512

	cmdOpen      = 1
	cmdAutostart = 2
	cmdQuit      = 3

	timerID       = 1
	refreshPeriod = 30 * time.Second
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type notifyIconData struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32 // union with the timeout
	InfoTitle       [64]uint16
	InfoFlags       uint32
	Guid            [16]byte
	BalloonIcon     uintptr
}

// tray is the one tray icon of the process. The window procedure is a plain callback
// with no user pointer, so it reaches the state through cur.
type tray struct {
	opts           Options
	hwnd           uintptr
	icon           uintptr
	taskbarCreated uint32
	tip            string
	inMenu         bool
}

var cur *tray

// Run shows the icon and serves its messages until ctx is cancelled or Quit Garret is
// chosen, then removes the icon. It blocks, so call it on its own goroutine. It
// returns an error if the icon could not be set up; the caller logs it and carries on.
func Run(ctx context.Context, opts Options) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("tray panic: %v", r)
		}
	}()

	pSetProcessDPIAware.Call() // best effort: the right icon size on a scaled display
	t := &tray{opts: opts}
	cur = t
	defer func() { cur = nil }()

	hinst, _, _ := pGetModuleHandle.Call(0)
	class, _ := syscall.UTF16PtrFromString(ClassName)
	wc := wndClassEx{
		Size:      uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:   syscall.NewCallback(wndProc),
		Instance:  hinst,
		ClassName: class,
	}
	if r, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %w", e)
	}
	defer pUnregisterClass.Call(uintptr(unsafe.Pointer(class)), hinst)

	r, _, _ := pRegisterWindowMessage.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	t.taskbarCreated = uint32(r)
	t.icon = loadIcon(opts)

	hwnd, _, e := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf16("Garret"))),
		0, 0, 0, 0, 0, 0, 0, hinst, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %w", e)
	}
	t.hwnd = hwnd
	t.tip = t.tooltip()
	if !t.notify(nimAdd) {
		pDestroyWindow.Call(hwnd)
		return errors.New("Shell_NotifyIcon: could not add the icon")
	}
	pSetTimer.Call(hwnd, timerID, uintptr(refreshPeriod/time.Millisecond), 0)

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			pPostMessage.Call(hwnd, wmClose, 0, 0)
		case <-stop:
		}
	}()

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	if t.icon != 0 {
		pDestroyIcon.Call(t.icon)
	}
	return nil
}

// PostQuit asks the tray window to quit, like the menu item does. It is what
// `garret stop` calls. It reports whether a tray window was found.
func PostQuit() bool {
	class, _ := syscall.UTF16PtrFromString(ClassName)
	hwnd, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		return false
	}
	r, _, _ := pPostMessage.Call(hwnd, wmClose, 0, 0)
	return r != 0
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func wndProc(hwnd, m, wparam, lparam uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			if cur != nil {
				cur.opts.logf("tray: %v", r)
			}
			ret, _, _ = pDefWindowProc.Call(hwnd, m, wparam, lparam)
		}
	}()
	t := cur
	if t == nil {
		ret, _, _ = pDefWindowProc.Call(hwnd, m, wparam, lparam)
		return ret
	}
	switch {
	case m == wmTrayIcon:
		switch uint32(lparam) & 0xffff {
		case wmLButtonUp, wmContextMenu, ninKeySelect:
			t.menu(wparam)
		case wmLButtonDbl:
			t.open()
		}
		return 0
	case m == wmTimer && wparam == timerID:
		t.refresh()
		return 0
	case m != 0 && m == uintptr(t.taskbarCreated):
		// Explorer restarted and its notification area is empty.
		t.tip = t.tooltip()
		if !t.notify(nimAdd) {
			t.opts.logf("tray: could not add the icon again after Explorer restarted")
		}
		return 0
	case m == wmClose:
		if t.opts.Quit != nil {
			t.opts.Quit()
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case m == wmDestroy:
		pKillTimer.Call(hwnd, timerID)
		t.notify(nimDelete)
		pPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ = pDefWindowProc.Call(hwnd, m, wparam, lparam)
	return ret
}

// tooltip reads the status; if that fails it keeps the text it has.
func (t *tray) tooltip() string {
	if t.opts.Status == nil {
		return "Garret: recording"
	}
	s, err := t.opts.Status()
	if err != nil {
		t.opts.logf("tray: read status: %v", err)
		if t.tip != "" {
			return t.tip
		}
		return "Garret: recording"
	}
	return Tooltip(s, time.Now())
}

func (t *tray) refresh() {
	t.tip = t.tooltip()
	t.notify(nimModify)
}

// notify sends one Shell_NotifyIcon message for the icon. NIM_ADD also selects
// version 4 behaviour.
func (t *tray) notify(op uintptr) bool {
	nid := notifyIconData{
		Hwnd:            t.hwnd,
		ID:              1,
		Flags:           nifMessage | nifIcon | nifTip | nifShowTip,
		CallbackMessage: wmTrayIcon,
		Icon:            t.icon,
		Version:         notifyVersion,
	}
	nid.Size = uint32(unsafe.Sizeof(nid))
	// szTip holds 127 characters and the terminating zero.
	tip := syscall.StringToUTF16(t.tip)
	if len(tip) > len(nid.Tip) {
		tip = tip[:len(nid.Tip)]
		tip[len(tip)-1] = 0
	}
	copy(nid.Tip[:], tip)
	r, _, e := pShellNotifyIcon.Call(op, uintptr(unsafe.Pointer(&nid)))
	if r == 0 {
		t.opts.logf("tray: Shell_NotifyIcon(%d): %v", op, e)
		return false
	}
	if op == nimAdd {
		r, _, e = pShellNotifyIcon.Call(nimSetVersion, uintptr(unsafe.Pointer(&nid)))
		if r == 0 {
			t.opts.logf("tray: Shell_NotifyIcon(NIM_SETVERSION): %v", e)
		}
	}
	return true
}

func (t *tray) open() {
	if t.opts.URL == "" {
		return
	}
	r, _, e := pShellExecute.Call(0, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(t.opts.URL))), 0, 0, 1)
	if r <= 32 {
		t.opts.logf("tray: open %s: ShellExecute returned %d (%v)", t.opts.URL, r, e)
	}
}

// menu shows the popup at the icon and does what was chosen. anchor is the packed
// screen position that version 4 sends with the message.
func (t *tray) menu(anchor uintptr) {
	if t.inMenu { // the shell can send both a click and a select for one click
		return
	}
	t.inMenu = true
	defer func() { t.inMenu = false }()

	x, y := int32(int16(anchor&0xffff)), int32(int16((anchor>>16)&0xffff))
	if x == 0 && y == 0 {
		var p point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		x, y = p.X, p.Y
	}
	h, _, _ := pCreatePopupMenu.Call()
	if h == 0 {
		t.opts.logf("tray: CreatePopupMenu failed")
		return
	}
	defer pDestroyMenu.Call(h)

	autoFlag := uintptr(mfString)
	if t.opts.Autostart != nil {
		if on, err := t.opts.Autostart(); err != nil {
			t.opts.logf("tray: read autostart: %v", err)
		} else if on {
			autoFlag |= mfChecked
		}
	}
	pAppendMenu.Call(h, mfString, cmdOpen, uintptr(unsafe.Pointer(utf16("Open Garret"))))
	pAppendMenu.Call(h, mfSeparator, 0, 0)
	pAppendMenu.Call(h, autoFlag, cmdAutostart, uintptr(unsafe.Pointer(utf16("Start with Windows"))))
	pAppendMenu.Call(h, mfString, cmdQuit, uintptr(unsafe.Pointer(utf16("Quit Garret"))))
	pSetMenuDefaultItem.Call(h, cmdOpen, 0)

	pSetForegroundWindow.Call(t.hwnd) // without this the menu stays open when you click elsewhere
	cmd, _, _ := pTrackPopupMenu.Call(h, tpmRightButton|tpmReturnCmd, uintptr(x), uintptr(y), 0, t.hwnd, 0)
	pPostMessage.Call(t.hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdOpen:
		t.open()
	case cmdAutostart:
		t.toggleAutostart(autoFlag&mfChecked != 0)
	case cmdQuit:
		pPostMessage.Call(t.hwnd, wmClose, 0, 0)
	}
}

func (t *tray) toggleAutostart(wasOn bool) {
	if t.opts.SetAutostart == nil {
		return
	}
	if err := t.opts.SetAutostart(!wasOn); err != nil {
		t.opts.logf("tray: set autostart %v: %v", !wasOn, err)
	}
}

// loadIcon builds the icon from the embedded file, picking the picture that fits the
// small icon size of this display. If that fails it uses the stock application icon,
// so there is still something to click.
func loadIcon(opts Options) uintptr {
	cx, _, _ := pGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := pGetSystemMetrics.Call(smCySmIcon)
	imgs, err := parseICO(iconFile)
	if err == nil {
		if im, ok := pickIcon(imgs, int(cx)); ok {
			h, _, e := pCreateIconFromResource.Call(uintptr(unsafe.Pointer(&im.Data[0])), uintptr(len(im.Data)), 1, 0x00030000, cx, cy, 0)
			if h != 0 {
				return h
			}
			err = e
		}
	}
	opts.logf("tray: load icon: %v; using the stock icon", err)
	h, _, _ := pLoadIcon.Call(0, idiApplication)
	return h
}
