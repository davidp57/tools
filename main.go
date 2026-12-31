package main

import (
	"errors"
	"flag"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/davidp57/tools/internal/activity"
	"github.com/davidp57/tools/internal/audio"
	"github.com/davidp57/tools/internal/flashalert"
	"github.com/davidp57/tools/internal/i18n"
	"github.com/davidp57/tools/internal/keeper"
	"github.com/davidp57/tools/internal/overlay"
	"github.com/davidp57/tools/internal/power"
	"github.com/davidp57/tools/internal/snap"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassExW   = user32.NewProc("RegisterClassExW")
	pCreateWindowExW    = user32.NewProc("CreateWindowExW")
	pDefWindowProcW     = user32.NewProc("DefWindowProcW")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pIsDialogMessageW   = user32.NewProc("IsDialogMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pShowWindow         = user32.NewProc("ShowWindow")
	pUpdateWindow       = user32.NewProc("UpdateWindow")
	pSetWindowTextW     = user32.NewProc("SetWindowTextW")
	pSendMessageW       = user32.NewProc("SendMessageW")
	pLoadCursorW        = user32.NewProc("LoadCursorW")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pMessageBoxW        = user32.NewProc("MessageBoxW")
	pAdjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	pGetSysColorBrush   = user32.NewProc("GetSysColorBrush")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")

	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pIsIconic               = user32.NewProc("IsIconic")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pFindWindowW            = user32.NewProc("FindWindowW")
	pRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
)

const (
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	bsDefPush     = 0x1
	cwUseDefault  = 0x80000000

	bsAutoCheckbox = 0x3

	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmEndSession     = 0x0016
	wmSettingChange  = 0x001A
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmCtlColorStatic = 0x0138
	bmSetCheck       = 0x00F1

	bnClicked     = 0
	swHide        = 0
	swShow        = 5
	swRestore     = 9
	colorWindow   = 5
	transparentBk = 1
	mbIconError   = 0x10
	idDefault     = 32512 // IDC_ARROW

	// Controls and menu items share these identifiers.
	idButton      = 100
	idFlashPause  = 101
	idFlashTest   = 102
	idFlashAlways = 103
	idOpen        = 104
	idQuit        = 105
	idSnapList    = 106
	idSnapAdd     = 107
	idSnapRemove  = 108
	// idSnapMenu is the first profile of the menu; the others follow.
	idSnapMenu = 200

	idTimer = 1
	idPoll  = 2
	idBlink = 3
	idSnap  = 4

	clientW = 420
	clientH = 552
)

const (
	className = "ToolsWindow"
	mutexName = `Local\Tools`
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

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type app struct {
	t                      *i18n.Text
	k                      *keeper.Keeper
	instance               uintptr
	dpi                    uintptr
	hwnd                   uintptr
	hidden                 bool
	status, detail, button uintptr
	font, boldFont         uintptr
	closed                 bool

	// FlashAlert
	flashStatus, flashDetail uintptr
	pauseButton, alwaysBox   uintptr
	endpoint                 *audio.Endpoint
	det                      flashalert.Detector
	lastRefresh              time.Time
	flash                    *overlay.Flash
	logPath                  string
	lastErr                  string
	lastErrAt                time.Time
	comReady                 bool
	taskbarCreated           uintptr
	trayAdded                bool
	trayTip                  string
	trayIcon                 string

	sn snapState
}

var theApp *app

func utf16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func ptr(s string) uintptr { return uintptr(unsafe.Pointer(utf16(s))) }

func setText(hwnd uintptr, s string) { pSetWindowTextW.Call(hwnd, ptr(s)) }

func (a *app) scale(v int) uintptr { return uintptr(v * int(a.dpi) / 96) }

func showError(owner uintptr, text string) {
	pMessageBoxW.Call(owner, ptr(text), ptr("Tools"), mbIconError)
}

// showWindow brings a window to the front, restoring it if minimized.
func showWindow(hwnd uintptr) {
	if iconic, _, _ := pIsIconic.Call(hwnd); iconic != 0 {
		pShowWindow.Call(hwnd, swRestore)
	} else {
		pShowWindow.Call(hwnd, swShow)
	}
	pSetForegroundWindow.Call(hwnd)
}

// singleInstance reports whether no other instance runs in the session. If one
// does and show is true, its window comes to the front.
func singleInstance(show bool) bool {
	// The handle stays open until the process exits.
	_, err := windows.CreateMutex(nil, false, utf16(mutexName))
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return true
	}
	if show {
		if hwnd, _, _ := pFindWindowW.Call(ptr(className), 0); hwnd != 0 {
			showWindow(hwnd)
		}
	}
	return false
}

func main() {
	runtime.LockOSThread()
	tray := flag.Bool("tray", false, "start hidden, in the notification area")
	flag.Parse()

	if !singleInstance(!*tray) {
		return
	}

	t := i18n.System()
	req, err := power.NewRequest(t.PowerReason)
	if err != nil {
		showError(0, t.PowerRequestFail+"\n"+err.Error())
		return
	}
	theApp = &app{t: t, k: keeper.New(req, activity.Session{}), hidden: *tray, logPath: logPath()}
	defer theApp.release()

	if err := theApp.run(); err != nil {
		showError(0, err.Error())
	}
}

func (a *app) run() error {
	a.instance, _, _ = pGetModuleHandleW.Call(0)
	a.dpi = 96
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d != 0 {
			a.dpi = d
		}
	}
	a.taskbarCreated, _, _ = pRegisterWindowMessageW.Call(ptr("TaskbarCreated"))

	class := utf16(className)
	cursor, _, _ := pLoadCursorW.Call(0, idDefault)
	brush, _, _ := pGetSysColorBrush.Call(colorWindow)
	wc := wndClassEx{
		WndProc:    syscall.NewCallback(wndProc),
		Instance:   a.instance,
		Icon:       a.loadIcon("APP", smCxIcon, smCyIcon),
		IconSm:     a.loadIcon("APP", smCxSmIcon, smCySmIcon),
		Cursor:     cursor,
		Background: brush,
		ClassName:  class,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW : %w", err)
	}

	style := uintptr(wsCaption | wsSysMenu | wsMinimizeBox)
	rc := rect{Right: int32(a.scale(clientW)), Bottom: int32(a.scale(clientH))}
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, 0)

	hwnd, _, err := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(class)), ptr("Tools"), style,
		cwUseDefault, cwUseDefault, uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top),
		0, 0, a.instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW : %w", err)
	}
	if !a.hidden {
		pShowWindow.Call(hwnd, swShow)
		pUpdateWindow.Call(hwnd)
	}

	var m msg
	for {
		r, _, err := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case 0:
			return nil
		case -1:
			return fmt.Errorf("GetMessageW : %w", err)
		}
		if ok, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); ok != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *app) createControls(hwnd uintptr) {
	fontHeight := uintptr(-int(a.scale(15)))
	a.font, _, _ = pCreateFontW.Call(fontHeight, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))
	a.boldFont, _, _ = pCreateFontW.Call(fontHeight, 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))

	child := func(class string, style uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr {
		c, _, _ := pCreateWindowExW.Call(0, ptr(class), 0, wsChild|wsVisible|style,
			a.scale(x), a.scale(y), a.scale(w), a.scale(h), hwnd, id, a.instance, 0)
		pSendMessageW.Call(c, wmSetFont, font, 1)
		return c
	}
	a.status = child("STATIC", 0, 20, 18, 380, 22, 0, a.boldFont)
	a.detail = child("STATIC", 0, 20, 44, 380, 44, 0, a.font)
	a.button = child("BUTTON", wsTabStop|bsDefPush, 20, 100, 130, 32, idButton, a.font)

	a.flashStatus = child("STATIC", 0, 20, 152, 380, 22, 0, a.boldFont)
	a.flashDetail = child("STATIC", 0, 20, 178, 380, 64, 0, a.font)
	a.alwaysBox = child("BUTTON", wsTabStop|bsAutoCheckbox, 20, 246, 380, 24, idFlashAlways, a.font)
	setText(a.alwaysBox, a.t.FlashAlways)
	a.pauseButton = child("BUTTON", wsTabStop, 20, 280, 130, 32, idFlashPause, a.font)
	test := child("BUTTON", wsTabStop, 160, 280, 130, 32, idFlashTest, a.font)
	setText(test, a.t.TestFlash)

	a.createSnapControls(hwnd, child)
}

func (a *app) refresh() {
	a.refreshKeeper()
	a.refreshFlash()
	a.refreshSnap()
	a.updateTray()
}

func (a *app) refreshKeeper() {
	active, elapsed := a.k.Elapsed()
	if active {
		setText(a.status, a.t.KeepOn)
		setText(a.detail, fmt.Sprintf(a.t.KeepOnInfo, keeper.FormatElapsed(elapsed)))
		setText(a.button, a.t.Stop)
		return
	}
	setText(a.status, a.t.KeepOff)
	setText(a.detail, a.t.KeepOffInfo)
	setText(a.button, a.t.Start)
}

func (a *app) refreshFlash() {
	device := a.t.NoDevice
	if a.endpoint != nil && a.endpoint.HasDevice() {
		device = fmt.Sprintf(a.t.Device, a.endpoint.Name())
	}
	switch {
	case a.endpoint == nil:
		setText(a.flashStatus, a.t.FlashUnavailable)
		setText(a.flashDetail, fmt.Sprintf(a.t.FlashInfoNoAudio, logName))
	case a.det.Paused:
		setText(a.flashStatus, a.t.FlashPaused)
		setText(a.flashDetail, a.t.FlashInfoPaused+"\n"+device)
	case a.det.Always:
		setText(a.flashStatus, a.t.FlashOn)
		setText(a.flashDetail, a.t.FlashInfoAlways+"\n"+device)
	default:
		setText(a.flashStatus, a.t.FlashOn)
		setText(a.flashDetail, a.t.FlashInfoMuted+"\n"+device)
	}
	if a.det.Paused {
		setText(a.pauseButton, a.t.Resume)
	} else {
		setText(a.pauseButton, a.t.Pause)
	}
	var checked uintptr
	if a.det.Always {
		checked = 1
	}
	pSendMessageW.Call(a.alwaysBox, bmSetCheck, checked, 0)
}

// command runs a button or a menu item of the notification icon.
func (a *app) command(hwnd, id uintptr) {
	switch id {
	case idButton:
		a.toggle(hwnd)
	case idFlashPause:
		a.det.Paused = !a.det.Paused
		a.log(fmt.Sprintf("pause %v", a.det.Paused))
		a.refresh()
	case idFlashAlways:
		a.det.Always = !a.det.Always
		a.log(fmt.Sprintf("always %v", a.det.Always))
		a.refresh()
	case idFlashTest:
		a.startFlash(hwnd, "test")
	case idSnapAdd:
		a.addProfiles(hwnd)
	case idSnapRemove:
		a.removeProfile()
	case idOpen:
		showWindow(hwnd)
	case idQuit:
		pDestroyWindow.Call(hwnd)
	default:
		if i := int(id) - idSnapMenu; i >= 0 && i < len(a.sn.profiles) {
			a.setProfile(a.sn.profiles[i])
		}
	}
}

func (a *app) toggle(hwnd uintptr) {
	if err := a.k.Toggle(); err != nil {
		showError(hwnd, err.Error())
	}
	active, _ := a.k.Elapsed()
	if active {
		pSetTimer.Call(hwnd, idTimer, 1000, 0)
	} else {
		pKillTimer.Call(hwnd, idTimer)
	}
	a.log(fmt.Sprintf("keep awake %v", active))
	a.refresh()
}

// release clears the power request; safe to call several times.
func (a *app) release() {
	if a.closed {
		return
	}
	a.closed = true
	_ = a.k.Close()
	a.restoreDock()
	a.log("stop")
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	a := theApp
	if message == a.taskbarCreated && message != 0 {
		// Explorer restarted, or was not ready when the application started.
		a.trayAdded = false
		a.addTray(hwnd)
		return 0
	}
	switch message {
	case wmCreate:
		a.hwnd = hwnd
		a.startSnap()
		a.createControls(hwnd)
		a.startAlert(hwnd)
		a.addTray(hwnd)
		a.refresh()
		return 0
	case wmCommand:
		code, id := (wParam>>16)&0xFFFF, wParam&0xFFFF
		switch {
		case code == lbnSelChange && id == idSnapList:
			a.selectProfile()
		case id == idOK && lParam == 0:
			// Enter adds the ratio typed in the edit box.
			if focus, _, _ := pGetFocus.Call(); focus == a.sn.edit {
				a.addProfiles(hwnd)
			}
		case code == bnClicked && lParam != 0:
			a.command(hwnd, id)
		}
		return 0
	case wmSnapKey:
		a.snapKey(wParam, snap.Side(lParam))
		return 0
	case wmTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp:
			showWindow(hwnd)
		case wmRButtonUp:
			a.showMenu(hwnd)
		}
		return 0
	case wmTimer:
		switch wParam {
		case idTimer:
			// Windows rejects simulated input while the session is locked, and
			// Teams shows "Away" then anyway: there is nothing worth reporting.
			_ = a.k.Tick()
			a.refreshKeeper()
		case idPoll:
			a.poll(hwnd)
		case idBlink:
			a.blink(hwnd)
		case idSnap:
			a.trackDrag()
		}
		return 0
	case wmSettingChange:
		// The taskbar theme may have changed: the icon follows it.
		a.updateTray()
		return 0
	case wmCtlColorStatic:
		pSetBkMode.Call(wParam, transparentBk)
		brush, _, _ := pGetSysColorBrush.Call(colorWindow)
		return brush
	case wmClose:
		// FlashAlert keeps running: the notification icon reopens the window.
		pShowWindow.Call(hwnd, swHide)
		return 0
	case wmEndSession:
		if wParam != 0 {
			a.release()
		}
		return 0
	case wmDestroy:
		pKillTimer.Call(hwnd, idTimer)
		a.stopAlert(hwnd)
		a.stopSnap()
		a.removeTray(hwnd)
		a.release()
		pDeleteObject.Call(a.font)
		pDeleteObject.Call(a.boldFont)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}
