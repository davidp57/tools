// Package keeper holds the start/stop state of the keep-awake request and of
// the presence simulation, independently of the Windows API and of the user
// interface.
package keeper

import (
	"fmt"
	"time"
)

// Requester is the system request that keeps the machine awake.
type Requester interface {
	Set() error
	Clear() error
	Close() error
}

// Presence is the user input idle time, which Teams watches to show "Away";
// keeping the machine awake does not reset it.
type Presence interface {
	Idle() (time.Duration, error)
	Nudge() error
}

// NudgeAfter is the idle time after which a neutral input is simulated: well
// below the few minutes Teams waits, and long enough to stay out of the way
// while the user is working.
const NudgeAfter = time.Minute

type Keeper struct {
	req      Requester
	presence Presence
	now      func() time.Time
	active   bool
	since    time.Time
}

func New(req Requester, p Presence) *Keeper {
	return &Keeper{req: req, presence: p, now: time.Now}
}

func (k *Keeper) Start() error {
	if k.active {
		return nil
	}
	if err := k.req.Set(); err != nil {
		return err
	}
	k.active = true
	k.since = k.now()
	return nil
}

func (k *Keeper) Stop() error {
	if !k.active {
		return nil
	}
	if err := k.req.Clear(); err != nil {
		return err
	}
	k.active = false
	k.since = time.Time{}
	return nil
}

func (k *Keeper) Toggle() error {
	if k.active {
		return k.Stop()
	}
	return k.Start()
}

// Elapsed returns whether the request is active and for how long.
func (k *Keeper) Elapsed() (bool, time.Duration) {
	if !k.active {
		return false, 0
	}
	return true, k.now().Sub(k.since)
}

// Tick simulates a neutral input once the user has been idle for NudgeAfter
// while the keeper is active. Call it periodically, every second or so.
func (k *Keeper) Tick() error {
	if !k.active {
		return nil
	}
	idle, err := k.presence.Idle()
	if err != nil {
		return err
	}
	if idle < NudgeAfter {
		return nil
	}
	return k.presence.Nudge()
}

// Close releases the request; the keeper must not be used afterwards.
func (k *Keeper) Close() error {
	stopErr := k.Stop()
	closeErr := k.req.Close()
	if stopErr != nil {
		return stopErr
	}
	return closeErr
}

// FormatElapsed renders a duration as hh:mm:ss.
func FormatElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}
