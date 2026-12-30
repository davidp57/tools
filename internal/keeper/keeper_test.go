package keeper

import (
	"errors"
	"testing"
	"time"
)

type fakeReq struct {
	sets, clears, closes int
	setErr               error
}

func (f *fakeReq) Set() error {
	if f.setErr != nil {
		return f.setErr
	}
	f.sets++
	return nil
}
func (f *fakeReq) Clear() error { f.clears++; return nil }
func (f *fakeReq) Close() error { f.closes++; return nil }

type fakePresence struct {
	idle   time.Duration
	nudges int
}

func (f *fakePresence) Idle() (time.Duration, error) { return f.idle, nil }
func (f *fakePresence) Nudge() error                 { f.nudges++; return nil }

func TestStartStopIsIdempotent(t *testing.T) {
	f := &fakeReq{}
	k := New(f, &fakePresence{})
	_ = k.Start()
	_ = k.Start()
	if f.sets != 1 {
		t.Fatalf("sets = %d, want 1", f.sets)
	}
	_ = k.Stop()
	_ = k.Stop()
	if f.clears != 1 {
		t.Fatalf("clears = %d, want 1", f.clears)
	}
	if active, _ := k.Elapsed(); active {
		t.Fatal("still active after Stop")
	}
}

func TestFailedStartStaysInactive(t *testing.T) {
	k := New(&fakeReq{setErr: errors.New("refused")}, &fakePresence{})
	if err := k.Start(); err == nil {
		t.Fatal("expected error")
	}
	if active, _ := k.Elapsed(); active {
		t.Fatal("active despite Set failure")
	}
}

func TestCloseReleasesActiveRequest(t *testing.T) {
	f := &fakeReq{}
	k := New(f, &fakePresence{})
	_ = k.Start()
	if err := k.Close(); err != nil {
		t.Fatal(err)
	}
	if f.clears != 1 || f.closes != 1 {
		t.Fatalf("clears=%d closes=%d, want 1 and 1", f.clears, f.closes)
	}
}

func TestElapsed(t *testing.T) {
	now := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	k := New(&fakeReq{}, &fakePresence{})
	k.now = func() time.Time { return now }
	_ = k.Toggle()
	now = now.Add(3*time.Hour + 4*time.Minute + 5*time.Second)
	active, d := k.Elapsed()
	if !active || FormatElapsed(d) != "03:04:05" {
		t.Fatalf("got %v %q", active, FormatElapsed(d))
	}
}

func TestTickNudgesOnlyWhenActiveAndIdle(t *testing.T) {
	cases := []struct {
		name   string
		active bool
		idle   time.Duration
		nudges int
	}{
		{"stopped", false, time.Hour, 0},
		{"user working", true, NudgeAfter - time.Second, 0},
		{"user away", true, NudgeAfter, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &fakePresence{idle: c.idle}
			k := New(&fakeReq{}, p)
			if c.active {
				_ = k.Start()
			}
			if err := k.Tick(); err != nil {
				t.Fatal(err)
			}
			if p.nudges != c.nudges {
				t.Fatalf("nudges = %d, want %d", p.nudges, c.nudges)
			}
		})
	}
}
