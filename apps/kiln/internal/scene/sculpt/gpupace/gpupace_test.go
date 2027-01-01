package gpupace

import (
	"testing"
	"time"
)

// TestPace runs 3 million items through dispatches that each wait for the machine and then take a time for every item, and checks how many dispatches that makes and how long the GPU is held by one.
func TestPace(t *testing.T) {
	for _, c := range []struct {
		name       string
		wait, each time.Duration
		dispatches int
		held       time.Duration
	}{
		{"idle and fast", time.Millisecond, 100 * time.Nanosecond, 20, 50 * time.Millisecond},
		{"busy and fast", 140 * time.Millisecond, 100 * time.Nanosecond, 20, 50 * time.Millisecond},
		{"very busy and fast", 450 * time.Millisecond, 100 * time.Nanosecond, 25, 50 * time.Millisecond},
		{"idle and slow", time.Millisecond, 20 * time.Microsecond, 400, 800 * time.Millisecond},
		{"idle and very slow", time.Millisecond, 100 * time.Microsecond, 1500, 850 * time.Millisecond},
		{"busy and slow", 140 * time.Millisecond, 20 * time.Microsecond, 400, 800 * time.Millisecond},
	} {
		p := Pace{Size: 1 << 13, Least: 1 << 10, Most: 1 << 18}
		dispatches, held := 0, time.Duration(0)
		for left := 3_000_000; left > 0; dispatches++ {
			n := min(left, p.Size)
			left -= n
			work := time.Duration(n) * c.each
			held = max(held, work)
			p.Took(n, c.wait+work)
		}
		if dispatches > c.dispatches || held > c.held {
			t.Errorf("%s: %d dispatches, want at most %d; one held the GPU for %v, want at most %v", c.name, dispatches, c.dispatches, held, c.held)
		}
	}
	p := Pace{Size: 1000, Least: 64, Most: 4000}
	if p.Took(100, 150*time.Millisecond); p.Size != 1000 {
		t.Errorf("the last, small dispatch of a bake sized the next one %d", p.Size)
	}
	for range 20 {
		p.Took(p.Size, time.Duration(p.Size)*10*time.Millisecond)
	}
	if p.Size != 64 {
		t.Errorf("after dispatches of 10 ms an item the size is %d, want the least", p.Size)
	}
}
