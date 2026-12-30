package power

import "testing"

func TestRequestLifecycle(t *testing.T) {
	r, err := NewRequest("tools test")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Set(); err != nil {
		t.Fatal(err)
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}
