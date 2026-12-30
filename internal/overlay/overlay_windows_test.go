package overlay

import (
	"runtime"
	"testing"
)

// Creates the frame on the real screens without showing it.
func TestStartCreatesFourBandsPerScreen(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	f, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	if want := 4 * len(monitors); len(f.bands) != want || want == 0 {
		t.Fatalf("bands = %d, want %d (4 per screen)", len(f.bands), want)
	}
	f.Close()
	f.Close()
	if len(f.bands) != 0 {
		t.Fatalf("bands = %d after Close, want 0", len(f.bands))
	}
}
