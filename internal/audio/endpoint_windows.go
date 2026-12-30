// Package audio reads the peak level and the mute state of the default output
// device through WASAPI (Windows Core Audio). The peak meter keeps measuring
// the signal while the device is muted.
package audio

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procPropVariantClear = ole32.NewProc("PropVariantClear")

	clsidMMDeviceEnumerator = mustGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator  = mustGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioMeterInfo      = mustGUID("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")
	iidIAudioEndpointVolume = mustGUID("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	pkeyDeviceFriendlyName  = propertyKey{mustGUID("{A45C254E-DF1C-4EFD-8020-67D146A850E0}"), 14}

	errNotFound = syscall.Errno(0x80070490) // HRESULT_FROM_WIN32(ERROR_NOT_FOUND)
)

const (
	clsctxAll   = 0x17
	eRender     = 0
	eMultimedia = 1
	stgmRead    = 0
	vtLPWStr    = 31
	// silentLevel is the master volume (0 to 1) below which nothing is heard.
	silentLevel = 0.01

	// Virtual table indexes. IUnknown takes 0 to 2; Release is 2.
	release                     = 2
	enumGetDefaultAudioEndpoint = 4
	deviceActivate              = 3
	deviceOpenPropertyStore     = 4
	deviceGetID                 = 5
	storeGetValue               = 5
	meterGetPeakValue           = 3
	volumeGetMasterLevelScalar  = 9
	volumeGetMute               = 15
)

// propertyKey mirrors PROPERTYKEY.
type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

// propVariant mirrors PROPVARIANT for a VT_LPWSTR value; the trailing word
// covers the largest member of its union.
type propVariant struct {
	vt  uint16
	_   [3]uint16
	str *uint16
	_   uintptr
}

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

// comCall calls method index of the COM interface obj and returns its HRESULT.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, index int, args ...uintptr) error {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, index*int(unsafe.Sizeof(uintptr(0)))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	if int32(hr) < 0 {
		return syscall.Errno(uint32(hr))
	}
	return nil
}

func releaseCOM(p *unsafe.Pointer) {
	if *p != nil {
		_ = comCall(*p, release)
		*p = nil
	}
}

// Endpoint follows the default output device. COM must be initialized on the
// calling thread, and every method must be called from that thread.
type Endpoint struct {
	enumerator unsafe.Pointer // IMMDeviceEnumerator
	meter      unsafe.Pointer // IAudioMeterInformation
	volume     unsafe.Pointer // IAudioEndpointVolume
	id, name   string
}

// Open creates the device enumerator; call Refresh to follow the default
// output device.
func Open() (*Endpoint, error) {
	e := &Endpoint{}
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&e.enumerator)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("CoCreateInstance(MMDeviceEnumerator): %w", syscall.Errno(uint32(hr)))
	}
	return e, nil
}

// Refresh follows a change of the default output device and reports whether
// it changed. Without an output device, Peak returns 0.
func (e *Endpoint) Refresh() (changed bool, err error) {
	var device unsafe.Pointer // IMMDevice
	err = comCall(e.enumerator, enumGetDefaultAudioEndpoint, eRender, eMultimedia, uintptr(unsafe.Pointer(&device)))
	if errors.Is(err, errNotFound) {
		changed = e.id != ""
		e.Invalidate()
		e.id, e.name = "", ""
		return changed, nil
	}
	if err != nil {
		return false, fmt.Errorf("GetDefaultAudioEndpoint: %w", err)
	}
	defer releaseCOM(&device)

	var idPtr *uint16
	if err := comCall(device, deviceGetID, uintptr(unsafe.Pointer(&idPtr))); err != nil {
		return false, fmt.Errorf("IMMDevice.GetId: %w", err)
	}
	id := windows.UTF16PtrToString(idPtr)
	windows.CoTaskMemFree(unsafe.Pointer(idPtr))
	if id == e.id && e.meter != nil && e.volume != nil {
		return false, nil
	}

	var meter, volume unsafe.Pointer
	if err := comCall(device, deviceActivate, uintptr(unsafe.Pointer(&iidIAudioMeterInfo)), clsctxAll, 0, uintptr(unsafe.Pointer(&meter))); err != nil {
		return false, fmt.Errorf("Activate(IAudioMeterInformation): %w", err)
	}
	if err := comCall(device, deviceActivate, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&volume))); err != nil {
		releaseCOM(&meter)
		return false, fmt.Errorf("Activate(IAudioEndpointVolume): %w", err)
	}
	e.Invalidate()
	changed = id != e.id
	e.meter, e.volume, e.id = meter, volume, id
	if changed {
		e.name = friendlyName(device)
	}
	return changed, nil
}

// friendlyName returns the name Windows shows for the device, or "" if it
// cannot be read.
func friendlyName(device unsafe.Pointer) string {
	var store unsafe.Pointer // IPropertyStore
	if comCall(device, deviceOpenPropertyStore, stgmRead, uintptr(unsafe.Pointer(&store))) != nil {
		return ""
	}
	defer releaseCOM(&store)
	var v propVariant
	if comCall(store, storeGetValue, uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&v))) != nil {
		return ""
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&v)))
	if v.vt != vtLPWStr || v.str == nil {
		return ""
	}
	return windows.UTF16PtrToString(v.str)
}

// HasDevice reports whether a default output device is followed.
func (e *Endpoint) HasDevice() bool { return e.meter != nil }

// Name returns the name of the followed device, or "" if unknown.
func (e *Endpoint) Name() string { return e.name }

// Invalidate releases the device interfaces, after an error such as a device
// removal, so that the next Refresh activates them again.
func (e *Endpoint) Invalidate() {
	releaseCOM(&e.meter)
	releaseCOM(&e.volume)
}

// Peak returns the current peak level of the device, between 0 and 1.
func (e *Endpoint) Peak() (float32, error) {
	if e.meter == nil {
		return 0, nil
	}
	var peak float32
	if err := comCall(e.meter, meterGetPeakValue, uintptr(unsafe.Pointer(&peak))); err != nil {
		return 0, fmt.Errorf("GetPeakValue: %w", err)
	}
	return peak, nil
}

// Silenced reports whether the device is muted or its volume is at zero.
func (e *Endpoint) Silenced() (bool, error) {
	if e.volume == nil {
		return false, nil
	}
	var mute int32
	if err := comCall(e.volume, volumeGetMute, uintptr(unsafe.Pointer(&mute))); err != nil {
		return false, fmt.Errorf("GetMute: %w", err)
	}
	if mute != 0 {
		return true, nil
	}
	var level float32
	if err := comCall(e.volume, volumeGetMasterLevelScalar, uintptr(unsafe.Pointer(&level))); err != nil {
		return false, fmt.Errorf("GetMasterVolumeLevelScalar: %w", err)
	}
	return level < silentLevel, nil
}

// Close releases every COM interface; the endpoint must not be used afterwards.
func (e *Endpoint) Close() {
	e.Invalidate()
	releaseCOM(&e.enumerator)
}
