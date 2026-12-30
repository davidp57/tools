package audio

import (
	"errors"
	"runtime"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// Runs against the real default output device: a wrong COM method index would
// crash or return garbage here.
func TestDefaultEndpoint(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && !errors.Is(err, syscall.Errno(1)) {
		t.Fatal(err)
	}
	defer windows.CoUninitialize()

	e, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	changed, err := e.Refresh()
	if err != nil {
		t.Fatal(err)
	}
	if !e.HasDevice() {
		t.Skip("no default output device")
	}
	if !changed {
		t.Fatal("first Refresh did not report the device")
	}
	if changed, err := e.Refresh(); err != nil || changed {
		t.Fatalf("second Refresh: changed=%v err=%v, want false and nil", changed, err)
	}
	if e.Name() == "" {
		t.Fatal("empty device name")
	}

	e.Invalidate()
	if changed, err := e.Refresh(); err != nil || changed || !e.HasDevice() {
		t.Fatalf("Refresh after Invalidate: changed=%v err=%v device=%v, want false, nil, true", changed, err, e.HasDevice())
	}

	peak, err := e.Peak()
	if err != nil {
		t.Fatal(err)
	}
	if peak < 0 || peak > 1 {
		t.Fatalf("peak = %v, want between 0 and 1", peak)
	}
	silenced, err := e.Silenced()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("device=%q peak=%v silenced=%v", e.Name(), peak, silenced)
}
