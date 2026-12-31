package overlay

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pSetWindowPos = user32.NewProc("SetWindowPos")

	zoneClassName = windows.StringToUTF16Ptr("ToolsSnapZone")
	zoneClassOK   bool
)

const (
	blue = 0xD77800 // COLORREF of RGB(0, 120, 215)

	// ZoneActive and ZoneIdle are the opacities of the target zone and of
	// the other zone.
	ZoneActive = 110
	ZoneIdle   = 40

	hwndTopmost      = ^uintptr(0) // HWND_TOPMOST (-1)
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	swpNoOwnerZOrder = 0x0200
)

func registerZone() error {
	if zoneClassOK {
		return nil
	}
	instance, _, _ = pGetModuleHandleW.Call(0)
	brush, _, _ := pCreateSolidBrush.Call(blue)
	wc := wndClassEx{
		WndProc:    pDefWindowProcW.Addr(),
		Instance:   instance,
		Background: brush,
		ClassName:  zoneClassName,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %w", err)
	}
	zoneClassOK = true
	return nil
}

// Zones shows the two snap zones of one screen: blue, translucent, above
// every window, click-through. All its methods must be called from the thread
// that runs the message loop, with the per-monitor DPI awareness context
// (physical pixels).
type Zones struct {
	wins  [2]uintptr
	shown [2][5]int32 // left, top, right, bottom, alpha; alpha 0 = hidden
}

// NewZones creates the two zone windows, hidden.
func NewZones() (*Zones, error) {
	if err := registerZone(); err != nil {
		return nil, err
	}
	z := &Zones{}
	for i := range z.wins {
		hwnd, _, err := pCreateWindowExW.Call(
			wsExTopmost|wsExTransparent|wsExToolWindow|wsExLayered|wsExNoActivate,
			uintptr(unsafe.Pointer(zoneClassName)), 0, wsPopup,
			0, 0, 0, 0, 0, 0, instance, 0)
		if hwnd == 0 {
			z.Close()
			return nil, fmt.Errorf("CreateWindowExW: %w", err)
		}
		z.wins[i] = hwnd
	}
	return z, nil
}

// Show shows zone i (0 or 1) on the rectangle with the opacity alpha (1-255),
// or hides it if alpha is 0. Nothing changes if the zone is already so.
func (z *Zones) Show(i int, left, top, right, bottom int32, alpha byte) {
	want := [5]int32{left, top, right, bottom, int32(alpha)}
	if alpha == 0 {
		want = [5]int32{}
	}
	if z.shown[i] == want {
		return
	}
	z.shown[i] = want
	if alpha == 0 {
		pShowWindow.Call(z.wins[i], swHide)
		return
	}
	pSetLayeredWindowAttributes.Call(z.wins[i], 0, uintptr(alpha), lwaAlpha)
	pSetWindowPos.Call(z.wins[i], hwndTopmost,
		uintptr(left), uintptr(top), uintptr(right-left), uintptr(bottom-top),
		swpNoActivate|swpShowWindow|swpNoOwnerZOrder)
}

// Hide hides both zones.
func (z *Zones) Hide() {
	for i := range z.wins {
		z.Show(i, 0, 0, 0, 0, 0)
	}
}

// Close destroys the zone windows; it is safe to call several times.
func (z *Zones) Close() {
	for i, w := range z.wins {
		if w != 0 {
			pDestroyWindow.Call(w)
		}
		z.wins[i] = 0
	}
	z.shown = [2][5]int32{}
}
