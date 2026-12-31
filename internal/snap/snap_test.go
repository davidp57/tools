package snap

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseProfiles(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"50, 60, 70", []int{50, 60, 70}},
		{"70;60 60\t10,90", []int{70, 60, 10, 90}},
	}
	for _, c := range cases {
		got, err := ParseProfiles(c.in)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseProfiles(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
		if again, _ := ParseProfiles(FormatProfiles(got)); !reflect.DeepEqual(again, got) {
			t.Errorf("FormatProfiles(%v) does not read back", got)
		}
	}
	for _, in := range []string{"", " , ", "9", "91", "60, abc", "62.5"} {
		if _, err := ParseProfiles(in); !errors.Is(err, ErrProfiles) {
			t.Errorf("ParseProfiles(%q) error = %v, want ErrProfiles", in, err)
		}
	}
}

func TestZonesSplitTheWorkArea(t *testing.T) {
	// A work area that does not start at 0: taskbar on the left, second screen.
	work := Rect{1980, 0, 3900, 1040}
	left, right := Zone(work, 60, Left), Zone(work, 60, Right)
	if left != (Rect{1980, 0, 3132, 1040}) || right != (Rect{3132, 0, 3900, 1040}) {
		t.Fatalf("zones = %v %v", left, right)
	}
}

func TestAt(t *testing.T) {
	bottom := Rect{0, 0, 1920, 1040} // work area, by taskbar position
	left := Rect{60, 0, 1920, 1080}
	right := Rect{0, 0, 1860, 1080}
	cases := []struct {
		name string
		work Rect
		x    int32
		all  bool
		want Side
	}{
		{"left edge", bottom, 0, false, Left},
		{"right edge", bottom, 1919, false, Right},
		{"middle without the secondary button", bottom, 500, false, None},
		{"left zone with the secondary button", bottom, 1000, true, Left},
		{"right zone with the secondary button", bottom, 1152, true, Right},
		{"on a left taskbar", left, 30, false, Left},
		{"last pixel of the band next to a left taskbar", left, 61, false, Left},
		{"after the band next to a left taskbar", left, 62, false, None},
		{"right edge with a left taskbar", left, 1919, false, Right},
		{"on a right taskbar", right, 1890, false, Right},
		{"first pixel of the band next to a right taskbar", right, 1858, false, Right},
		{"before the band next to a right taskbar", right, 1857, false, None},
	}
	for _, c := range cases {
		if got := At(c.work, 60, c.x, c.all, 2); got != c.want {
			t.Errorf("%s: At(x=%d) = %v, want %v", c.name, c.x, got, c.want)
		}
	}
}

func TestPlaceCoversTheInvisibleBorders(t *testing.T) {
	window := Rect{93, 100, 907, 607}
	frame := Rect{100, 100, 900, 600} // 7 px invisible borders left, right and bottom
	got := Place(Rect{0, 0, 1152, 1040}, window, frame)
	if got != (Rect{-7, 0, 1159, 1047}) {
		t.Fatalf("Place = %v", got)
	}
}

func TestStepAndNeighbour(t *testing.T) {
	if side, next := Step(None, Left); side != Left || next {
		t.Errorf("Step(None, Left) = %v, %v", side, next)
	}
	if side, next := Step(Right, Left); side != Left || next {
		t.Errorf("Step(Right, Left) = %v, %v", side, next)
	}
	if side, next := Step(Left, Left); side != Right || !next {
		t.Errorf("Step(Left, Left) = %v, %v", side, next)
	}

	screens := []Rect{
		{0, 0, 1920, 1080},
		{-1920, 0, 0, 1080},
		{1920, -1200, 3840, 0}, // right, but above: no vertical overlap
		{3840, 0, 5760, 1080},  // right, farther, same row
	}
	if got := Neighbour(screens, 0, Left); got != 1 {
		t.Errorf("left of 0 = %d, want 1", got)
	}
	if got := Neighbour(screens, 0, Right); got != 3 {
		t.Errorf("right of 0 = %d, want 3", got)
	}
	if got := Neighbour(screens, 1, Left); got != -1 {
		t.Errorf("left of 1 = %d, want -1", got)
	}
}
