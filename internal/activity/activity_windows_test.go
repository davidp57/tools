package activity

import (
	"testing"
	"time"
)

// Runs against the real session: a zero-pixel move must reset the idle time,
// otherwise Teams still switches to "Away".
func TestNudgeResetsIdle(t *testing.T) {
	var s Session
	deadline := time.Now().Add(10 * time.Second)
	for {
		idle, err := s.Idle()
		if err != nil {
			t.Fatal(err)
		}
		if idle >= 500*time.Millisecond {
			break
		}
		if time.Now().After(deadline) {
			t.Skip("real input in progress, idle time cannot be measured")
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := s.Nudge(); err != nil {
		t.Fatal(err)
	}

	// The input thread processes the event asynchronously.
	var idle time.Duration
	for range 20 {
		var err error
		if idle, err = s.Idle(); err != nil {
			t.Fatal(err)
		}
		if idle < 200*time.Millisecond {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("idle = %v after Nudge, want < 200ms", idle)
}
