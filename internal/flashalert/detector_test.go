package flashalert

import (
	"testing"
	"time"
)

const pollEvery = 40 * time.Millisecond

type segment struct {
	loud bool
	dur  time.Duration
}

func sound(d time.Duration) segment { return segment{true, d} }
func quiet(d time.Duration) segment { return segment{false, d} }

// run samples the detector every pollEvery, as the application does, and
// returns the number of flashes.
func run(d *Detector, silenced bool, segments ...segment) int {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	flashes := 0
	for _, s := range segments {
		var peak float32
		if s.loud {
			peak = 0.3
		}
		for end := now.Add(s.dur); now.Before(end); now = now.Add(pollEvery) {
			if d.Sample(now, peak, silenced) {
				flashes++
			}
		}
	}
	return flashes
}

func TestSample(t *testing.T) {
	cases := []struct {
		name     string
		det      Detector
		silenced bool
		segments []segment
		want     int
	}{
		{"muted sound flashes once", Detector{}, true, []segment{sound(time.Second)}, 1},
		{"long sound flashes once", Detector{}, true, []segment{sound(10 * time.Second)}, 1},
		{"audible sound does not flash", Detector{}, false, []segment{sound(time.Second)}, 0},
		{"always flashes audible sound", Detector{Always: true}, false, []segment{sound(time.Second)}, 1},
		{"pause suppresses flash", Detector{Paused: true}, true, []segment{sound(time.Second)}, 0},
		{"sounds 5 s apart flash each", Detector{}, true, []segment{
			sound(time.Second), quiet(4 * time.Second),
			sound(time.Second), quiet(4 * time.Second),
			sound(time.Second),
		}, 3},
		{"sounds 1 s apart flash once", Detector{}, true, []segment{
			sound(300 * time.Millisecond), quiet(700 * time.Millisecond),
			sound(300 * time.Millisecond), quiet(700 * time.Millisecond),
			sound(300 * time.Millisecond),
		}, 1},
		{"new sound inside cooldown does not flash", Detector{}, true, []segment{
			sound(200 * time.Millisecond), quiet(2 * time.Second), sound(time.Second),
		}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := c.det
			if got := run(&d, c.silenced, c.segments...); got != c.want {
				t.Fatalf("flashes = %d, want %d", got, c.want)
			}
		})
	}
}

func TestThresholdIsExclusive(t *testing.T) {
	var d Detector
	if d.Sample(time.Now(), Threshold, true) {
		t.Fatal("flash at exactly Threshold")
	}
}

func TestFlashedStartsCooldown(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	var d Detector
	d.Flashed(now)
	if d.Sample(now.Add(Cooldown-pollEvery), 0.3, true) {
		t.Fatal("flash inside the cooldown of a test flash")
	}
	var e Detector
	e.Flashed(now)
	if !e.Sample(now.Add(Cooldown+pollEvery), 0.3, true) {
		t.Fatal("no flash after the cooldown of a test flash")
	}
}
