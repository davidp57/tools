package main

import (
	"fmt"
	"slices"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/davidp57/tools/internal/overlay"
	"github.com/davidp57/tools/internal/snap"
)

var (
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")

	pSetWinEventHook              = user32.NewProc("SetWinEventHook")
	pUnhookWinEvent               = user32.NewProc("UnhookWinEvent")
	pSetWindowsHookExW            = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx          = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx               = user32.NewProc("CallNextHookEx")
	pGetAsyncKeyState             = user32.NewProc("GetAsyncKeyState")
	pGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	pGetAncestor                  = user32.NewProc("GetAncestor")
	pGetWindowLongPtrW            = user32.NewProc("GetWindowLongPtrW")
	pGetWindowThreadProcessId     = user32.NewProc("GetWindowThreadProcessId")
	pGetGUIThreadInfo             = user32.NewProc("GetGUIThreadInfo")
	pIsWindow                     = user32.NewProc("IsWindow")
	pIsWindowVisible              = user32.NewProc("IsWindowVisible")
	pIsZoomed                     = user32.NewProc("IsZoomed")
	pGetWindowRect                = user32.NewProc("GetWindowRect")
	pSetWindowPos                 = user32.NewProc("SetWindowPos")
	pSendMessageTimeoutW          = user32.NewProc("SendMessageTimeoutW")
	pMonitorFromPoint             = user32.NewProc("MonitorFromPoint")
	pMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	pEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	pSystemParametersInfoW        = user32.NewProc("SystemParametersInfoW")
	pSendInput                    = user32.NewProc("SendInput")
	pGetWindowTextW               = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW         = user32.NewProc("GetWindowTextLengthW")
	pGetFocus                     = user32.NewProc("GetFocus")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	pDwmGetWindowAttribute        = dwmapi.NewProc("DwmGetWindowAttribute")

	winEventCallback = syscall.NewCallback(winEventProc)
	mouseCallback    = syscall.NewCallback(mouseProc)
	keyCallback      = syscall.NewCallback(keyProc)
	monitorCallback  = syscall.NewCallback(collectMonitor)
)

const (
	eventMoveSizeStart     = 0x000A
	eventMoveSizeEnd       = 0x000B
	winEventOutOfContext   = 0x0000
	winEventSkipOwnProcess = 0x0002

	whKeyboardLL  = 13
	whMouseLL     = 14
	wmKeyDown     = 0x0100
	wmSysKeyDown  = 0x0104
	wmNcHitTest   = 0x0084
	wmRButtonDown = 0x0204
	wmSnapKey     = 0x8002 // WM_APP + 2: wParam = window, lParam = snap.Side

	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12
	vkLeft    = 0x25
	vkRight   = 0x27
	vkLWin    = 0x5B
	vkRWin    = 0x5C
	// vkDummy is a key code that no keyboard has. Windows opens the Start
	// menu when the Win key goes up with no other key in between: this key
	// press replaces the arrow that Tools takes.
	vkDummy       = 0xFF
	llkhfInjected = 0x10
	inputKeyboard = 1
	keyEventFUp   = 0x2

	htLeft        = 10 // HTLEFT to HTBOTTOMRIGHT are the resize borders
	htBottomRight = 17
	smtoAbortHung = 0x2
	guiInMoveSize = 0x2

	gaRoot                  = 2
	gwlStyle                = ^uintptr(15) // GWL_STYLE (-16)
	gwlExStyle              = ^uintptr(19) // GWL_EXSTYLE (-20)
	wsThickFrame            = 0x00040000
	wsExToolWindow          = 0x00000080
	monitorDefaultToNearest = 2
	swpNoZOrder             = 0x0004
	swpNoActivate           = 0x0010

	spiGetDockMoving = 0x0090
	spiSetDockMoving = 0x0091
	spifSendChange   = 0x2

	dwmwaExtendedFrameBounds = 9
	perMonitorAwareV2        = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)

	snapInterval = 15 * time.Millisecond
	// edgePixels is the width of the band, on each side of a screen, that
	// selects a zone without the secondary button.
	edgePixels = 2

	registryKey         = `Software\Tools`
	profilesValue       = "SnapProfiles"
	ratioValue          = "SnapRatio"
	lbAddString         = 0x0180
	lbResetContent      = 0x0184
	lbSetCurSel         = 0x0186
	lbGetCurSel         = 0x0188
	lbnSelChange        = 1
	lbsNotify           = 0x0001
	lbsNoIntegralHeight = 0x0100
	wsVScroll           = 0x00200000
	wsExClientEdge      = 0x00000200
	esNumber            = 0x2000
	emSetCueBanner      = 0x1501
	idOK                = 1 // Enter in the window, through IsDialogMessage
)

// placement is a window that Tools put in a zone.
type placement struct {
	side snap.Side
	rect snap.Rect // window rectangle after the placement
}

type snapState struct {
	ok       bool // the window moves are followed
	profiles []int
	ratio    int
	placed   map[uintptr]placement
	dockOff  bool // Tools turned off the drag-to-edge snap of Windows

	winHook, keyHook, mouseHook uintptr

	// The window being moved, 0 if none.
	drag      uintptr
	all       bool // the secondary button was clicked during the move
	target    snap.Side
	targetMon uintptr
	zones     *overlay.Zones

	status, detail, list, edit uintptr
}

type monitorInfo struct {
	Size  uint32
	Rect  snap.Rect
	Work  snap.Rect
	Flags uint32
}

type guiThreadInfo struct {
	Size                                               uint32
	Flags                                              uint32
	Active, Focus, Capture, MenuOwner, MoveSize, Caret uintptr
	CaretRect                                          snap.Rect
}

type kbdLLHook struct {
	Vk, Scan, Flags, Time uint32
	Extra                 uintptr
}

// keyInput mirrors INPUT with KEYBDINPUT, padded to the size of the union.
type keyInput struct {
	Type     uint32
	_        uint32
	Vk, Scan uint16
	Flags    uint32
	Time     uint32
	Extra    uintptr
	_        [8]byte
}

// physical makes the calls of this thread use physical pixels on every
// screen, whatever the scale of each one. Call the returned function to undo.
func physical() func() {
	if pSetThreadDpiAwarenessContext.Find() != nil {
		return func() {}
	}
	old, _, _ := pSetThreadDpiAwarenessContext.Call(perMonitorAwareV2)
	if old == 0 {
		return func() {}
	}
	return func() { pSetThreadDpiAwarenessContext.Call(old) }
}

func windowRect(hwnd uintptr) snap.Rect {
	var r snap.Rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

// frameRect returns the visible part of a window, without the invisible
// resize borders.
func frameRect(hwnd uintptr) snap.Rect {
	var r snap.Rect
	if pDwmGetWindowAttribute.Find() == nil {
		if hr, _, _ := pDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds,
			uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr == 0 {
			return r
		}
	}
	return windowRect(hwnd)
}

func monitorRects(hmon uintptr) (screen, work snap.Rect) {
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi)))
	return mi.Rect, mi.Work
}

var enumerated []uintptr

func collectMonitor(hmon, _ uintptr, _ *snap.Rect, _ uintptr) uintptr {
	enumerated = append(enumerated, hmon)
	return 1
}

func isDown(vk uintptr) bool {
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

// snappable reports whether a window is a visible, resizable top-level window.
func snappable(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
		return false
	}
	if root, _, _ := pGetAncestor.Call(hwnd, gaRoot); root != hwnd {
		return false
	}
	style, _, _ := pGetWindowLongPtrW.Call(hwnd, gwlStyle)
	ex, _, _ := pGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	return style&wsThickFrame != 0 && ex&wsExToolWindow == 0
}

// startSnap reads the profiles, follows the window moves and the Win+Left and
// Win+Right keys, and turns off the drag-to-edge snap of Windows.
func (a *app) startSnap() {
	a.sn.profiles, a.sn.ratio = loadProfiles()
	a.sn.placed = map[uintptr]placement{}
	h, _, err := pSetWinEventHook.Call(eventMoveSizeStart, eventMoveSizeEnd, 0,
		winEventCallback, 0, 0, winEventOutOfContext|winEventSkipOwnProcess)
	if h == 0 {
		a.logError(fmt.Errorf("SetWinEventHook: %w", err))
		return
	}
	a.sn.winHook, a.sn.ok = h, true
	if k, _, err := pSetWindowsHookExW.Call(whKeyboardLL, keyCallback, a.instance, 0); k != 0 {
		a.sn.keyHook = k
	} else {
		a.logError(fmt.Errorf("SetWindowsHookExW keyboard: %w", err))
	}

	var on uint32
	if r, _, _ := pSystemParametersInfoW.Call(spiGetDockMoving, 0, uintptr(unsafe.Pointer(&on)), 0); r != 0 && on != 0 {
		// Without SPIF_UPDATEINIFILE: the user setting comes back at the next
		// sign-in, even if Tools stops without restoring it.
		if r, _, err := pSystemParametersInfoW.Call(spiSetDockMoving, 0, 0, spifSendChange); r != 0 {
			a.sn.dockOff = true
			a.log("windows drag snap off")
		} else {
			a.logError(fmt.Errorf("SystemParametersInfoW SPI_SETDOCKMOVING: %w", err))
		}
	}
	a.log("snap " + snap.Label(a.sn.ratio))
}

func (a *app) stopSnap() {
	a.dragStop()
	if a.sn.zones != nil {
		a.sn.zones.Close()
		a.sn.zones = nil
	}
	if a.sn.keyHook != 0 {
		pUnhookWindowsHookEx.Call(a.sn.keyHook)
		a.sn.keyHook = 0
	}
	if a.sn.winHook != 0 {
		pUnhookWinEvent.Call(a.sn.winHook)
		a.sn.winHook = 0
	}
	a.restoreDock()
}

// restoreDock gives back the drag-to-edge snap of Windows; safe to call
// several times.
func (a *app) restoreDock() {
	if !a.sn.dockOff {
		return
	}
	pSystemParametersInfoW.Call(spiSetDockMoving, 1, 0, spifSendChange)
	a.sn.dockOff = false
	a.log("windows drag snap restored")
}

func winEventProc(_, event, hwnd, idObject, idChild, _, _ uintptr) uintptr {
	a := theApp
	// OBJID_WINDOW and CHILDID_SELF: the window itself.
	if hwnd == 0 || idObject != 0 || idChild != 0 {
		return 0
	}
	switch event {
	case eventMoveSizeStart:
		a.dragStart(hwnd)
	case eventMoveSizeEnd:
		a.dragEnd(hwnd)
	}
	return 0
}

// resizing reports whether the pointer is on a resize border of the window:
// the move-size loop that starts is then a resize, not a move.
func resizing(hwnd uintptr) bool {
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	lParam := uintptr(uint16(pt.X)) | uintptr(uint16(pt.Y))<<16
	var hit uintptr
	if r, _, _ := pSendMessageTimeoutW.Call(hwnd, wmNcHitTest, 0, lParam, smtoAbortHung, 100,
		uintptr(unsafe.Pointer(&hit))); r == 0 {
		return false
	}
	return hit >= htLeft && hit <= htBottomRight
}

func (a *app) dragStart(hwnd uintptr) {
	// A window moved by hand leaves its zone.
	delete(a.sn.placed, hwnd)
	a.dragStop()
	if !snappable(hwnd) {
		return
	}
	defer physical()()
	if resizing(hwnd) {
		return
	}
	if a.sn.zones == nil {
		z, err := overlay.NewZones()
		if err != nil {
			a.logError(err)
		}
		a.sn.zones = z
	}
	a.sn.drag, a.sn.all, a.sn.target = hwnd, false, snap.None
	if m, _, err := pSetWindowsHookExW.Call(whMouseLL, mouseCallback, a.instance, 0); m != 0 {
		a.sn.mouseHook = m
	} else {
		a.logError(fmt.Errorf("SetWindowsHookExW mouse: %w", err))
	}
	pSetTimer.Call(a.hwnd, idSnap, uintptr(snapInterval/time.Millisecond), 0)
}

func (a *app) dragEnd(hwnd uintptr) {
	if hwnd != a.sn.drag {
		return
	}
	a.updateTarget()
	side, mon := a.sn.target, a.sn.targetMon
	a.dragStop()
	if side != snap.None {
		a.place(hwnd, side, mon)
		a.log("snap " + side.String())
	}
}

// dragStop ends the follow-up of a move; safe to call several times.
func (a *app) dragStop() {
	pKillTimer.Call(a.hwnd, idSnap)
	if a.sn.mouseHook != 0 {
		pUnhookWindowsHookEx.Call(a.sn.mouseHook)
		a.sn.mouseHook = 0
	}
	if a.sn.zones != nil {
		a.sn.zones.Hide()
	}
	a.sn.drag, a.sn.target = 0, snap.None
}

// trackDrag runs every snapInterval during a move.
func (a *app) trackDrag() {
	hwnd := a.sn.drag
	if hwnd == 0 {
		return
	}
	// The end of the move can be lost (window closed during the move): never
	// keep the mouse hook after it.
	thread, _, _ := pGetWindowThreadProcessId.Call(hwnd, 0)
	gti := guiThreadInfo{}
	gti.Size = uint32(unsafe.Sizeof(gti))
	if r, _, _ := pGetGUIThreadInfo.Call(thread, uintptr(unsafe.Pointer(&gti))); r == 0 || gti.Flags&guiInMoveSize == 0 {
		a.dragStop()
		return
	}
	a.updateTarget()
}

// updateTarget finds the target zone under the pointer and shows it.
func (a *app) updateTarget() {
	defer physical()()
	var pt point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// MonitorFromPoint takes the POINT by value, in one register.
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(pt.X))|uintptr(uint32(pt.Y))<<32, monitorDefaultToNearest)
	screen, work := monitorRects(mon)
	side := snap.At(screen, work, a.sn.ratio, pt.X, a.sn.all, edgePixels)
	a.sn.target, a.sn.targetMon = side, mon
	if a.sn.zones == nil {
		return
	}
	for i, s := range [2]snap.Side{snap.Left, snap.Right} {
		var alpha byte
		switch {
		case s == side:
			alpha = overlay.ZoneActive
		case a.sn.all:
			alpha = overlay.ZoneIdle
		}
		z := snap.Zone(work, a.sn.ratio, s)
		a.sn.zones.Show(i, z.Left, z.Top, z.Right, z.Bottom, alpha)
	}
}

// mouseProc runs only during a move: a click of the secondary button shows
// or hides both zones, and no window receives it.
func mouseProc(nCode, wParam, lParam uintptr) uintptr {
	a := theApp
	if int32(nCode) == 0 && a.sn.drag != 0 {
		switch wParam {
		case wmRButtonDown:
			a.sn.all = !a.sn.all
			return 1
		case wmRButtonUp:
			return 1
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, nCode, wParam, lParam)
	return r
}

// keyProc takes Win+Left and Win+Right for the foreground window. The work
// happens later, in the message loop: a low-level hook must return quickly.
func keyProc(nCode, wParam uintptr, k *kbdLLHook) uintptr {
	a := theApp
	if int32(nCode) == 0 && (wParam == wmKeyDown || wParam == wmSysKeyDown) && k.Flags&llkhfInjected == 0 {
		dir := snap.None
		switch k.Vk {
		case vkLeft:
			dir = snap.Left
		case vkRight:
			dir = snap.Right
		}
		if dir != snap.None && (isDown(vkLWin) || isDown(vkRWin)) &&
			!isDown(vkShift) && !isDown(vkControl) && !isDown(vkMenu) {
			if fg, _, _ := pGetForegroundWindow.Call(); snappable(fg) {
				pPostMessageW.Call(a.hwnd, wmSnapKey, fg, uintptr(dir))
				return 1
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(0, nCode, wParam, uintptr(unsafe.Pointer(k)))
	return r
}

func pressDummyKey() {
	in := [2]keyInput{
		{Type: inputKeyboard, Vk: vkDummy},
		{Type: inputKeyboard, Vk: vkDummy, Flags: keyEventFUp},
	}
	pSendInput.Call(2, uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}

// snapKey runs Win+Left or Win+Right (dir) on a window.
func (a *app) snapKey(hwnd uintptr, dir snap.Side) {
	pressDummyKey()
	if ok, _, _ := pIsWindow.Call(hwnd); ok == 0 {
		return
	}
	defer physical()()
	current := snap.None
	if p, ok := a.sn.placed[hwnd]; ok && p.rect == windowRect(hwnd) {
		current = p.side
	}
	mon, _, _ := pMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	side, next := snap.Step(current, dir)
	if next {
		enumerated = enumerated[:0]
		pEnumDisplayMonitors.Call(0, 0, monitorCallback, 0)
		screens := make([]snap.Rect, len(enumerated))
		cur := -1
		for i, m := range enumerated {
			screens[i], _ = monitorRects(m)
			if m == mon {
				cur = i
			}
		}
		if cur < 0 {
			return
		}
		n := snap.Neighbour(screens, cur, dir)
		if n < 0 {
			return
		}
		mon = enumerated[n]
	}
	a.place(hwnd, side, mon)
	a.log("snap key " + side.String())
}

// place puts the visible frame of a window on a zone of a screen.
func (a *app) place(hwnd uintptr, side snap.Side, mon uintptr) {
	defer physical()()
	if z, _, _ := pIsZoomed.Call(hwnd); z != 0 {
		pShowWindow.Call(hwnd, swRestore)
	}
	_, work := monitorRects(mon)
	zone := snap.Zone(work, a.sn.ratio, side)
	// A window that changes screen can resize itself for the new scale:
	// the second pass corrects it.
	for range 2 {
		window, frame := windowRect(hwnd), frameRect(hwnd)
		if frame == zone {
			break
		}
		r := snap.Place(zone, window, frame)
		pSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top),
			uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpNoActivate)
	}
	a.sn.placed[hwnd] = placement{side: side, rect: windowRect(hwnd)}
}

// setProfile selects a profile, saves it, and moves the windows that Tools
// placed to the new zones.
func (a *app) setProfile(ratio int) {
	a.sn.ratio = ratio
	a.saveProfiles()
	a.log("profile " + snap.Label(ratio))
	restore := physical()
	for hwnd, p := range a.sn.placed {
		if ok, _, _ := pIsWindow.Call(hwnd); ok == 0 {
			delete(a.sn.placed, hwnd)
			continue
		}
		if iconic, _, _ := pIsIconic.Call(hwnd); iconic != 0 {
			continue
		}
		if windowRect(hwnd) != p.rect {
			delete(a.sn.placed, hwnd)
			continue
		}
		mon, _, _ := pMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
		a.place(hwnd, p.side, mon)
	}
	restore()
	a.refresh()
}

func loadProfiles() ([]int, int) {
	profiles := slices.Clone(snap.DefaultProfiles)
	ratio := profiles[0]
	k, err := registry.OpenKey(registry.CURRENT_USER, registryKey, registry.QUERY_VALUE)
	if err != nil {
		return profiles, ratio
	}
	defer k.Close()
	if s, _, err := k.GetStringValue(profilesValue); err == nil {
		if p, err := snap.ParseProfiles(s); err == nil {
			profiles, ratio = p, p[0]
		}
	}
	if v, _, err := k.GetIntegerValue(ratioValue); err == nil && slices.Contains(profiles, int(v)) {
		ratio = int(v)
	}
	return profiles, ratio
}

func (a *app) saveProfiles() {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, registryKey, registry.SET_VALUE)
	if err != nil {
		a.logError(fmt.Errorf("save profiles: %w", err))
		return
	}
	defer k.Close()
	if err := k.SetStringValue(profilesValue, snap.FormatProfiles(a.sn.profiles)); err != nil {
		a.logError(fmt.Errorf("save profiles: %w", err))
	}
	if err := k.SetDWordValue(ratioValue, uint32(a.sn.ratio)); err != nil {
		a.logError(fmt.Errorf("save profiles: %w", err))
	}
}

func (a *app) createSnapControls(hwnd uintptr, child func(class string, style uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr) {
	a.sn.status = child("STATIC", 0, 20, 332, 380, 22, 0, a.boldFont)
	a.sn.detail = child("STATIC", 0, 20, 358, 380, 64, 0, a.font)
	a.sn.list, _, _ = pCreateWindowExW.Call(wsExClientEdge, ptr("LISTBOX"), 0,
		wsChild|wsVisible|wsTabStop|wsVScroll|lbsNotify|lbsNoIntegralHeight,
		a.scale(20), a.scale(432), a.scale(150), a.scale(100), hwnd, idSnapList, a.instance, 0)
	pSendMessageW.Call(a.sn.list, wmSetFont, a.font, 1)
	a.sn.edit, _, _ = pCreateWindowExW.Call(wsExClientEdge, ptr("EDIT"), 0, wsChild|wsVisible|wsTabStop|esNumber,
		a.scale(185), a.scale(434), a.scale(90), a.scale(26), hwnd, 0, a.instance, 0)
	pSendMessageW.Call(a.sn.edit, wmSetFont, a.font, 1)
	pSendMessageW.Call(a.sn.edit, emSetCueBanner, 0, ptr(a.t.RatioCue))
	setText(child("BUTTON", wsTabStop, 285, 432, 115, 30, idSnapAdd, a.font), a.t.Add)
	setText(child("BUTTON", wsTabStop, 185, 472, 215, 30, idSnapRemove, a.font), a.t.Remove)
	a.fillProfiles()
}

// fillProfiles writes the profiles in the list.
func (a *app) fillProfiles() {
	pSendMessageW.Call(a.sn.list, lbResetContent, 0, 0)
	for _, p := range a.sn.profiles {
		pSendMessageW.Call(a.sn.list, lbAddString, 0, ptr(snap.Label(p)))
	}
}

func (a *app) refreshSnap() {
	if !a.sn.ok {
		setText(a.sn.status, a.t.SnapUnavailable)
		setText(a.sn.detail, fmt.Sprintf(a.t.SnapInfoFail, logName))
	} else {
		setText(a.sn.status, fmt.Sprintf(a.t.SnapOn, snap.Label(a.sn.ratio)))
		setText(a.sn.detail, a.t.SnapInfo)
	}
	pSendMessageW.Call(a.sn.list, lbSetCurSel, uintptr(slices.Index(a.sn.profiles, a.sn.ratio)), 0)
}

// selectProfile makes the profile selected in the list the current one.
func (a *app) selectProfile() {
	i, _, _ := pSendMessageW.Call(a.sn.list, lbGetCurSel, 0, 0)
	if int(i) >= 0 && int(i) < len(a.sn.profiles) && a.sn.profiles[i] != a.sn.ratio {
		a.setProfile(a.sn.profiles[i])
	}
}

// addProfiles adds the ratios typed in the edit box to the profiles and makes
// the first one current.
func (a *app) addProfiles(hwnd uintptr) {
	n, _, _ := pGetWindowTextLengthW.Call(a.sn.edit)
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(a.sn.edit, uintptr(unsafe.Pointer(&buf[0])), n+1)
	added, err := snap.ParseProfiles(windows.UTF16ToString(buf))
	if err != nil {
		showError(hwnd, a.t.RatioInvalid)
		return
	}
	for _, p := range added {
		if !slices.Contains(a.sn.profiles, p) {
			a.sn.profiles = append(a.sn.profiles, p)
		}
	}
	slices.Sort(a.sn.profiles)
	setText(a.sn.edit, "")
	a.fillProfiles()
	a.setProfile(added[0])
}

// removeProfile removes the profile selected in the list; the last profile
// stays. If it was the current profile, the next one in the list becomes it.
func (a *app) removeProfile() {
	i, _, _ := pSendMessageW.Call(a.sn.list, lbGetCurSel, 0, 0)
	if int(i) < 0 || int(i) >= len(a.sn.profiles) || len(a.sn.profiles) == 1 {
		return
	}
	removed := a.sn.profiles[i]
	a.sn.profiles = slices.Delete(a.sn.profiles, int(i), int(i)+1)
	a.fillProfiles()
	a.log("profile removed " + snap.Label(removed))
	ratio := a.sn.ratio
	if ratio == removed {
		ratio = a.sn.profiles[min(int(i), len(a.sn.profiles)-1)]
	}
	a.setProfile(ratio)
}
