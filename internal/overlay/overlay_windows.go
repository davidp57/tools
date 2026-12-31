// Package overlay draws windows above every other window, that let clicks
// through and never take focus: the flash (an orange frame on the edges of
// every screen) and the snap zones.
package overlay

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")

	pRegisterClassExW             = user32.NewProc("RegisterClassExW")
	pCreateWindowExW              = user32.NewProc("CreateWindowExW")
	pDestroyWindow                = user32.NewProc("DestroyWindow")
	pShowWindow                   = user32.NewProc("ShowWindow")
	pDefWindowProcW               = user32.NewProc("DefWindowProcW")
	pSetLayeredWindowAttributes   = user32.NewProc("SetLayeredWindowAttributes")
	pEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	pCreateSolidBrush             = gdi32.NewProc("CreateSolidBrush")
	pGetModuleHandleW             = kernel32.NewProc("GetModuleHandleW")
	pGetDpiForMonitor             = shcore.NewProc("GetDpiForMonitor")

	className            = windows.StringToUTF16Ptr("ToolsFlashBand")
	enumMonitorsCallback = syscall.NewCallback(enumMonitor)

	registered bool
	instance   uintptr
	monitors   []monitor
)

const (
	// Blinks is the number of times the frame appears.
	Blinks = 3
	// BlinkInterval is the time between two steps of the blink.
	BlinkInterval = 180 * time.Millisecond

	thickness = 14     // pixels at 100 % scale
	orange    = 0x8CFF // COLORREF of RGB(255, 140, 0)

	perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)

	wsPopup          = 0x80000000
	wsExTopmost      = 0x00000008
	wsExTransparent  = 0x00000020
	wsExToolWindow   = 0x00000080
	wsExLayered      = 0x00080000
	wsExNoActivate   = 0x08000000
	lwaAlpha         = 0x2
	swHide           = 0
	swShowNoActivate = 4
	mdtEffectiveDpi  = 0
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

type rect struct{ Left, Top, Right, Bottom int32 }

type monitor struct {
	bounds rect
	dpi    int32
}

func enumMonitor(hmon, _ uintptr, r *rect, _ uintptr) uintptr {
	m := monitor{bounds: *r, dpi: 96}
	if pGetDpiForMonitor.Find() == nil {
		var dpiX, dpiY uint32
		if hr, _, _ := pGetDpiForMonitor.Call(hmon, mdtEffectiveDpi,
			uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); hr == 0 && dpiX != 0 {
			m.dpi = int32(dpiX)
		}
	}
	monitors = append(monitors, m)
	return 1
}

func register() error {
	if registered {
		return nil
	}
	instance, _, _ = pGetModuleHandleW.Call(0)
	brush, _, _ := pCreateSolidBrush.Call(orange)
	wc := wndClassEx{
		WndProc:    pDefWindowProcW.Addr(),
		Instance:   instance,
		Background: brush,
		ClassName:  className,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassExW: %w", err)
	}
	registered = true
	return nil
}

// Flash is a frame being blinked. All its methods must be called from the
// thread that runs the message loop.
type Flash struct {
	bands []uintptr
	step  int
}

// Start creates the frame, hidden, on every screen. Call Step right away, then
// every BlinkInterval until it returns false.
func Start() (*Flash, error) {
	if err := register(); err != nil {
		return nil, err
	}
	// Physical pixels on every screen, whatever the scale of each one.
	if pSetThreadDpiAwarenessContext.Find() == nil {
		if old, _, _ := pSetThreadDpiAwarenessContext.Call(perMonitorAwareV2); old != 0 {
			defer pSetThreadDpiAwarenessContext.Call(old)
		}
	}
	monitors = monitors[:0]
	pEnumDisplayMonitors.Call(0, 0, enumMonitorsCallback, 0)
	if len(monitors) == 0 {
		return nil, errors.New("EnumDisplayMonitors: no screen")
	}

	f := &Flash{}
	for _, m := range monitors {
		b := m.bounds
		t := thickness * m.dpi / 96
		w, h := b.Right-b.Left, b.Bottom-b.Top
		for _, s := range [4][4]int32{
			{b.Left, b.Top, w, t},
			{b.Left, b.Bottom - t, w, t},
			{b.Left, b.Top, t, h},
			{b.Right - t, b.Top, t, h},
		} {
			hwnd, _, err := pCreateWindowExW.Call(
				wsExTopmost|wsExTransparent|wsExToolWindow|wsExLayered|wsExNoActivate,
				uintptr(unsafe.Pointer(className)), 0, wsPopup,
				uintptr(s[0]), uintptr(s[1]), uintptr(s[2]), uintptr(s[3]),
				0, 0, instance, 0)
			if hwnd == 0 {
				f.Close()
				return nil, fmt.Errorf("CreateWindowExW: %w", err)
			}
			pSetLayeredWindowAttributes.Call(hwnd, 0, 255, lwaAlpha)
			f.bands = append(f.bands, hwnd)
		}
	}
	return f, nil
}

// Step shows or hides the frame in turn. It returns false, with the frame
// destroyed, once the frame has appeared Blinks times.
func (f *Flash) Step() bool {
	f.step++
	cmd := uintptr(swHide)
	if f.step%2 == 1 {
		cmd = swShowNoActivate
	}
	for _, b := range f.bands {
		pShowWindow.Call(b, cmd)
	}
	if f.step >= 2*Blinks {
		f.Close()
		return false
	}
	return true
}

// Close destroys the frame; it is safe to call several times.
func (f *Flash) Close() {
	for _, b := range f.bands {
		pDestroyWindow.Call(b)
	}
	f.bands = nil
}
