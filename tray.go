package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/davidp57/tools/internal/snap"
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	pShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
	pLoadImageW         = user32.NewProc("LoadImageW")
	pGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	pCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	pAppendMenuW        = user32.NewProc("AppendMenuW")
	pSetMenuDefaultItem = user32.NewProc("SetMenuDefaultItem")
	pTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu        = user32.NewProc("DestroyMenu")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pPostMessageW       = user32.NewProc("PostMessageW")
)

const (
	wmNull      = 0x0000
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
	wmTray      = 0x8001 // WM_APP + 1

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	mfString    = 0x0
	mfChecked   = 0x8
	mfPopup     = 0x10
	mfSeparator = 0x800

	tpmRightButton = 0x2
	tpmNoNotify    = 0x80
	tpmReturnCmd   = 0x100

	imageIcon   = 1
	lrShared    = 0x8000
	smCxIcon    = 11
	smCyIcon    = 12
	smCxSmIcon  = 49
	smCySmIcon  = 50
	trayIconUID = 1
)

// notifyIconData mirrors NOTIFYICONDATAW.
type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

type point struct{ X, Y int32 }

// loadIcon loads an icon resource of the executable (see winres/winres.json)
// at the size given by the system metrics cx and cy.
func (a *app) loadIcon(name string, cx, cy uintptr) uintptr {
	w, _, _ := pGetSystemMetrics.Call(cx)
	h, _, _ := pGetSystemMetrics.Call(cy)
	icon, _, _ := pLoadImageW.Call(a.instance, ptr(name), imageIcon, w, h, lrShared)
	return icon
}

// lightTaskbar reports whether the taskbar uses the light theme.
func lightTaskbar() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("SystemUsesLightTheme")
	return err == nil && v != 0
}

// trayState returns the tooltip and the icon resource of the notification
// area. The tool is filled while the keep-awake request is active, hollow
// otherwise; an orange border shows that FlashAlert is active.
func (a *app) trayState() (string, string) {
	theme := "D"
	if lightTaskbar() {
		theme = "L"
	}
	keep, keepBit := a.t.StateOff, "0"
	if active, _ := a.k.Elapsed(); active {
		keep, keepBit = a.t.StateOn, "1"
	}
	flash, flashBit := a.t.StateOn, "1"
	switch {
	case a.endpoint == nil:
		flash, flashBit = a.t.StateUnavailable, "0"
	case a.det.Paused:
		flash, flashBit = a.t.StatePaused, "0"
	}
	tip := "Tools\n" + fmt.Sprintf(a.t.TrayLine, a.t.KeepAwake, keep) + "\n" + fmt.Sprintf(a.t.TrayLine, "FlashAlert", flash) +
		"\n" + fmt.Sprintf(a.t.TrayLine, "Snap", a.snapTip())
	return tip, "TRAY_" + theme + keepBit + flashBit
}

func (a *app) snapTip() string {
	if !a.sn.ok {
		return a.t.StateUnavailable
	}
	return snap.Label(a.sn.ratio)
}

func (a *app) notify(hwnd uintptr, message uintptr, tip string, icon string) bool {
	nid := notifyIconData{Wnd: hwnd, ID: trayIconUID, CallbackMessage: wmTray}
	nid.Size = uint32(unsafe.Sizeof(nid))
	nid.Flags = nifMessage | nifIcon | nifTip
	nid.Icon = a.loadIcon(icon, smCxSmIcon, smCySmIcon)
	t, _ := windows.UTF16FromString(tip)
	copy(nid.Tip[:len(nid.Tip)-1], t)
	r, _, _ := pShellNotifyIconW.Call(message, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func (a *app) addTray(hwnd uintptr) {
	tip, icon := a.trayState()
	if a.notify(hwnd, nimAdd, tip, icon) {
		a.trayAdded, a.trayTip, a.trayIcon = true, tip, icon
		a.log("tray icon added")
		return
	}
	// Explorer is not ready yet: TaskbarCreated will arrive once it is.
	a.log("tray icon not added, waiting for the taskbar")
}

// updateTray changes the icon and its tooltip only when they differ.
func (a *app) updateTray() {
	if !a.trayAdded {
		return
	}
	tip, icon := a.trayState()
	if tip == a.trayTip && icon == a.trayIcon {
		return
	}
	if a.notify(a.hwnd, nimModify, tip, icon) {
		a.trayTip, a.trayIcon = tip, icon
	}
}

func (a *app) removeTray(hwnd uintptr) {
	if !a.trayAdded {
		return
	}
	nid := notifyIconData{Wnd: hwnd, ID: trayIconUID}
	nid.Size = uint32(unsafe.Sizeof(nid))
	pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	a.trayAdded = false
}

func (a *app) showMenu(hwnd uintptr) {
	menu, _, _ := pCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer pDestroyMenu.Call(menu)
	item := func(id uintptr, text string, checked bool) {
		flags := uintptr(mfString)
		if checked {
			flags |= mfChecked
		}
		pAppendMenuW.Call(menu, flags, id, ptr(text))
	}
	separator := func() { pAppendMenuW.Call(menu, mfSeparator, 0, 0) }

	keepActive, _ := a.k.Elapsed()
	item(idOpen, a.t.Open, false)
	separator()
	item(idButton, a.t.KeepAwake, keepActive)
	item(idFlashPause, a.t.PauseFlashAlert, a.det.Paused)
	item(idFlashAlways, a.t.FlashAlways, a.det.Always)
	item(idFlashTest, a.t.TestFlash, false)
	if a.sn.ok {
		if sub, _, _ := pCreatePopupMenu.Call(); sub != 0 {
			for i, p := range a.sn.profiles {
				flags := uintptr(mfString)
				if p == a.sn.ratio {
					flags |= mfChecked
				}
				pAppendMenuW.Call(sub, flags, uintptr(idSnapMenu+i), ptr(snap.Label(p)))
			}
			// The submenu belongs to the menu, which destroys it.
			pAppendMenuW.Call(menu, mfPopup, sub, ptr(fmt.Sprintf(a.t.TrayLine, "Snap", snap.Label(a.sn.ratio))))
		}
	}
	separator()
	item(idQuit, a.t.Quit, false)
	pSetMenuDefaultItem.Call(menu, idOpen, 0)

	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Without the foreground, the menu does not close when clicking elsewhere.
	pSetForegroundWindow.Call(hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmRightButton|tpmNoNotify|tpmReturnCmd,
		uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	pPostMessageW.Call(hwnd, wmNull, 0, 0)
	if cmd != 0 {
		a.command(hwnd, cmd)
	}
}
