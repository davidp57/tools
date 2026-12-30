// Package power wraps the Windows power request API (PowerCreateRequest).
package power

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procCreateReq    = kernel32.NewProc("PowerCreateRequest")
	procSetRequest   = kernel32.NewProc("PowerSetRequest")
	procClearRequest = kernel32.NewProc("PowerClearRequest")
)

const (
	powerRequestContextVersion      = 0
	powerRequestContextSimpleString = 0x1
	// PowerRequestSystemRequired prevents automatic sleep, but lets the
	// display turn off and the session lock as usual.
	powerRequestSystemRequired = 1
)

// reasonContext mirrors REASON_CONTEXT; the padding covers the larger
// "Detailed" member of its union.
type reasonContext struct {
	Version uint32
	Flags   uint32
	Reason  *uint16
	_       [16]byte
}

type Request struct {
	h windows.Handle
}

// NewRequest creates a power request; reason is shown by `powercfg /requests`.
func NewRequest(reason string) (*Request, error) {
	r, err := windows.UTF16PtrFromString(reason)
	if err != nil {
		return nil, err
	}
	ctx := reasonContext{Version: powerRequestContextVersion, Flags: powerRequestContextSimpleString, Reason: r}
	h, _, callErr := procCreateReq.Call(uintptr(unsafe.Pointer(&ctx)))
	runtime.KeepAlive(&ctx)
	if windows.Handle(h) == windows.InvalidHandle || h == 0 {
		return nil, fmt.Errorf("PowerCreateRequest: %w", callErr)
	}
	return &Request{h: windows.Handle(h)}, nil
}

func (r *Request) Set() error {
	if ok, _, err := procSetRequest.Call(uintptr(r.h), powerRequestSystemRequired); ok == 0 {
		return fmt.Errorf("PowerSetRequest: %w", err)
	}
	return nil
}

func (r *Request) Clear() error {
	if ok, _, err := procClearRequest.Call(uintptr(r.h), powerRequestSystemRequired); ok == 0 {
		return fmt.Errorf("PowerClearRequest: %w", err)
	}
	return nil
}

func (r *Request) Close() error {
	return windows.CloseHandle(r.h)
}
