// Package snap holds the rules of the two-zone snap: profiles, zones, and the
// zone under the pointer. It has no Windows dependency (unit tested).
//
// A profile is a ratio: the width of the left zone, in percent of the work
// area. The right zone takes the rest.
package snap

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	MinRatio = 10
	MaxRatio = 90
)

// DefaultProfiles are the profiles until the user saves other ones.
var DefaultProfiles = []int{50, 60, 70}

// ErrProfiles is returned for a profile list that cannot be read.
var ErrProfiles = errors.New("profiles: whole numbers from 10 to 90, separated by commas")

// Rect is a rectangle in physical screen pixels; Right and Bottom are excluded.
type Rect struct{ Left, Top, Right, Bottom int32 }

func (r Rect) Width() int32 { return r.Right - r.Left }

// Side is a zone of a screen.
type Side int

const (
	None Side = iota
	Left
	Right
)

func (s Side) String() string {
	switch s {
	case Left:
		return "left"
	case Right:
		return "right"
	}
	return "none"
}

func (s Side) opposite() Side {
	switch s {
	case Left:
		return Right
	case Right:
		return Left
	}
	return None
}

// Label returns the name of a profile, for example "60 / 40".
func Label(ratio int) string { return fmt.Sprintf("%d / %d", ratio, 100-ratio) }

// ParseProfiles reads a list such as "50, 60 70". Duplicates are removed and
// the order is kept.
func ParseProfiles(s string) ([]int, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' })
	var profiles []int
	seen := map[int]bool{}
	for _, f := range fields {
		v, err := strconv.Atoi(f)
		if err != nil || v < MinRatio || v > MaxRatio {
			return nil, ErrProfiles
		}
		if !seen[v] {
			seen[v] = true
			profiles = append(profiles, v)
		}
	}
	if len(profiles) == 0 {
		return nil, ErrProfiles
	}
	return profiles, nil
}

// FormatProfiles is the reverse of ParseProfiles.
func FormatProfiles(profiles []int) string {
	parts := make([]string, len(profiles))
	for i, p := range profiles {
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ", ")
}

func split(work Rect, ratio int) int32 {
	return work.Left + int32(int64(work.Width())*int64(ratio)/100)
}

// Zone returns the rectangle of one side of the work area.
func Zone(work Rect, ratio int, side Side) Rect {
	z := work
	switch side {
	case Left:
		z.Right = split(work, ratio)
	case Right:
		z.Left = split(work, ratio)
	}
	return z
}

// At returns the zone to target for the pointer x during a window move.
// work is the work area of the screen (without the taskbar). With all (the
// secondary button was clicked), the zone under the pointer counts; otherwise
// only a band of edge pixels on each side of the work area does, plus what is
// beyond it: a taskbar on the left or right side of the screen.
func At(work Rect, ratio int, x int32, all bool, edge int32) Side {
	if all {
		if x < split(work, ratio) {
			return Left
		}
		return Right
	}
	switch {
	case x < work.Left+edge:
		return Left
	case x >= work.Right-edge:
		return Right
	}
	return None
}

// Place returns the window rectangle that puts the visible frame of a window
// exactly on zone. window is the window rectangle, frame its visible part:
// Windows 10 and 11 windows have invisible resize borders.
func Place(zone, window, frame Rect) Rect {
	return Rect{
		Left:   zone.Left - (frame.Left - window.Left),
		Top:    zone.Top - (frame.Top - window.Top),
		Right:  zone.Right + (window.Right - frame.Right),
		Bottom: zone.Bottom + (window.Bottom - frame.Bottom),
	}
}

// Step returns where Win+Left or Win+Right (dir) sends a window that is in the
// zone current. A window already in the zone of that direction goes to the
// opposite zone of the next screen in that direction (next is true).
func Step(current, dir Side) (side Side, next bool) {
	if current == dir {
		return dir.opposite(), true
	}
	return dir, false
}

// Neighbour returns the index of the screen closest to screens[cur] in the
// direction dir, or -1 if there is none.
func Neighbour(screens []Rect, cur int, dir Side) int {
	c := screens[cur]
	best, bestDist := -1, int32(0)
	for i, s := range screens {
		var dist int32
		switch {
		case i == cur:
			continue
		case dir == Left && s.Right <= c.Left:
			dist = c.Left - s.Right
		case dir == Right && s.Left >= c.Right:
			dist = s.Left - c.Right
		default:
			continue
		}
		// Prefer the screen that overlaps vertically, then the nearest one.
		if s.Bottom <= c.Top || s.Top >= c.Bottom {
			dist += 1 << 20
		}
		if best < 0 || dist < bestDist {
			best, bestDist = i, dist
		}
	}
	return best
}
