package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"github.com/davidp57/tools/internal/audio"
	"github.com/davidp57/tools/internal/flashalert"
	"github.com/davidp57/tools/internal/overlay"
)

const (
	logName       = "tools.log"
	pollInterval  = 40 * time.Millisecond
	deviceRefresh = 3 * time.Second
	// errorRepeat is the minimum time between two log lines for the same error.
	errorRepeat = time.Minute
)

// logPath returns tools.log next to the executable.
func logPath() string {
	exe, err := os.Executable()
	if err != nil {
		return logName
	}
	return filepath.Join(filepath.Dir(exe), logName)
}

func (a *app) log(msg string) {
	f, err := os.OpenFile(a.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\r\n", time.Now().Format("2006-01-02 15:04:05.000"), msg)
}

func (a *app) logError(err error) {
	msg := err.Error()
	if msg == a.lastErr && time.Since(a.lastErrAt) < errorRepeat {
		return
	}
	a.lastErr, a.lastErrAt = msg, time.Now()
	a.log("error " + msg)
}

// startAlert opens the default output device and starts polling its peak
// meter. Without it, FlashAlert stays unavailable; the test flash still works.
func (a *app) startAlert(hwnd uintptr) {
	a.log("start")
	// S_FALSE (1): COM was already initialized on this thread.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && !errors.Is(err, syscall.Errno(1)) {
		a.logError(fmt.Errorf("CoInitializeEx: %w", err))
		return
	}
	a.comReady = true
	e, err := audio.Open()
	if err != nil {
		a.logError(err)
		return
	}
	a.endpoint = e
	a.refreshDevice()
	pSetTimer.Call(hwnd, idPoll, uintptr(pollInterval/time.Millisecond), 0)
}

func (a *app) stopAlert(hwnd uintptr) {
	pKillTimer.Call(hwnd, idPoll)
	pKillTimer.Call(hwnd, idBlink)
	if a.flash != nil {
		a.flash.Close()
		a.flash = nil
	}
	if a.endpoint != nil {
		a.endpoint.Close()
		a.endpoint = nil
	}
	if a.comReady {
		windows.CoUninitialize()
		a.comReady = false
	}
}

func (a *app) refreshDevice() {
	a.lastRefresh = time.Now()
	changed, err := a.endpoint.Refresh()
	switch {
	case err != nil:
		a.logError(err)
	case changed && a.endpoint.HasDevice():
		a.log("output device: " + a.endpoint.Name())
		a.refresh()
	case changed:
		a.log("no output device")
		a.refresh()
	}
}

// poll reads the peak meter; it runs every pollInterval.
func (a *app) poll(hwnd uintptr) {
	if time.Since(a.lastRefresh) >= deviceRefresh {
		a.refreshDevice()
	}
	now := time.Now()
	peak, err := a.endpoint.Peak()
	if err != nil {
		a.retry(err)
		return
	}
	silenced := false
	if peak > flashalert.Threshold {
		if silenced, err = a.endpoint.Silenced(); err != nil {
			a.retry(err)
			return
		}
	}
	if a.det.Sample(now, peak, silenced) {
		a.startFlash(hwnd, "sound")
	}
}

// retry logs a device error and activates the device again on the next poll.
func (a *app) retry(err error) {
	a.logError(err)
	a.endpoint.Invalidate()
	a.lastRefresh = time.Time{}
}

func (a *app) startFlash(hwnd uintptr, reason string) {
	if a.flash != nil {
		return
	}
	f, err := overlay.Start()
	if err != nil {
		a.logError(err)
		return
	}
	a.det.Flashed(time.Now())
	a.log("flash " + reason)
	a.flash = f
	f.Step()
	pSetTimer.Call(hwnd, idBlink, uintptr(overlay.BlinkInterval/time.Millisecond), 0)
}

func (a *app) blink(hwnd uintptr) {
	if a.flash == nil || !a.flash.Step() {
		pKillTimer.Call(hwnd, idBlink)
		a.flash = nil
	}
}
