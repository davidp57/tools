// Package flashalert decides when a sound starts on the output device, so that
// a visual flash can replace it while the device is muted. It does not depend
// on the Windows API.
package flashalert

import "time"

const (
	// Threshold is the peak level above which the device is playing a sound.
	Threshold = 0.005
	// QuietGap is the silence after which a sound counts as a new one.
	QuietGap = 1500 * time.Millisecond
	// SoundEnd is how long the level must stay below Threshold to end a sound.
	SoundEnd = 400 * time.Millisecond
	// Cooldown is the minimum time between two flashes.
	Cooldown = 3 * time.Second
)

// Detector turns peak-meter samples into flash decisions.
type Detector struct {
	// Paused suppresses every flash.
	Paused bool
	// Always flashes even when the device is audible.
	Always bool

	playing   bool
	lastSound time.Time
	lastFlash time.Time
}

// Sample records a peak-meter reading taken at now and reports whether a flash
// must start. silenced is true when the device is muted or at zero volume.
func (d *Detector) Sample(now time.Time, peak float32, silenced bool) bool {
	if peak <= Threshold {
		if d.playing && now.Sub(d.lastSound) > SoundEnd {
			d.playing = false
		}
		return false
	}
	flash := !d.playing &&
		now.Sub(d.lastSound) > QuietGap &&
		now.Sub(d.lastFlash) > Cooldown &&
		!d.Paused &&
		(d.Always || silenced)
	if flash {
		d.lastFlash = now
	}
	d.playing = true
	d.lastSound = now
	return flash
}

// Flashed records a flash started outside Sample, such as a test, so that the
// cooldown applies to it too.
func (d *Detector) Flashed(now time.Time) {
	d.lastFlash = now
}
