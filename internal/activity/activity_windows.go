// Package activity reads the session idle time, the counter Teams watches to
// switch to "Away", and resets it with a neutral simulated input.
package activity

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procGetLastInputInfo = user32.NewProc("GetLastInputInfo")
	procSendInput        = user32.NewProc("SendInput")
	procGetTickCount     = kernel32.NewProc("GetTickCount")
)

const (
	inputMouse      = 0
	mouseEventFMove = 0x0001
)

type lastInputInfo struct {
	Size uint32
	Time uint32
}

// mouseInput and input mirror MOUSEINPUT and INPUT; MOUSEINPUT is the largest
// member of the INPUT union, so it sets the size expected by SendInput.
type mouseInput struct {
	Dx, Dy    int32
	MouseData uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type input struct {
	Type uint32
	Mi   mouseInput
}

// Session acts on the input of the current Windows session.
type Session struct{}

// Idle returns the time elapsed since the last keyboard or mouse input.
func (Session) Idle() (time.Duration, error) {
	lii := lastInputInfo{Size: uint32(unsafe.Sizeof(lastInputInfo{}))}
	if ok, _, err := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii))); ok == 0 {
		return 0, fmt.Errorf("GetLastInputInfo: %w", err)
	}
	now, _, _ := procGetTickCount.Call()
	// Both are 32-bit tick counts: the unsigned subtraction survives the wraparound.
	return time.Duration(uint32(now)-lii.Time) * time.Millisecond, nil
}

// Nudge simulates a zero-pixel mouse move: the pointer stays still and no
// application receives a keystroke, but Windows counts it as user input.
func (Session) Nudge() error {
	in := input{Type: inputMouse, Mi: mouseInput{Flags: mouseEventFMove}}
	if n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)); n != 1 {
		return fmt.Errorf("SendInput: %w", err)
	}
	return nil
}
