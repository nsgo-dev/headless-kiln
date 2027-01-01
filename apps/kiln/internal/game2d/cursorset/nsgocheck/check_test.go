// Package nsgocheck compiles a Go file kiln cursor generated, kept as cursors_test.go beside its PNGs and refreshed by cursorset's TestGoFileMatchesNSGoCheck -update, against NSGo's real core package.
package nsgocheck

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// TestCursorsLoadInNSGo holds the generated values to what NSGo reads from them: each cursor's embedded 1x and 2x PNGs measure 16 points, the hotspots and fallbacks are the generator's, and the busy frames show for a tenth of a second.
func TestCursorsLoadInNSGo(t *testing.T) {
	for name, c := range map[string]*core.CustomCursor{"arrow": Arrow, "resize-ew": ResizeEW, "busy": Busy, "busy frame 1": BusyFrames[1]} {
		if c.Empty() {
			t.Fatalf("%s is empty", name)
		}
		if s := c.LogicalSize(); s.Width != 16 || s.Height != 16 {
			t.Errorf("%s measures %v points, want 16", name, s)
		}
		src, density := c.SelectSource(2)
		if density != 2 || len(src.Data) == 0 {
			t.Errorf("%s has no 2x image", name)
		}
	}
	if Arrow.Hotspot != (core.Point{X: 2, Y: 0}) || Arrow.Fallback != core.CursorDefault {
		t.Errorf("arrow: %+v", Arrow.Hotspot)
	}
	if ResizeEW.Hotspot != (core.Point{X: 8, Y: 7}) || ResizeEW.Fallback != core.CursorColResize {
		t.Errorf("resize-ew: %+v", ResizeEW.Hotspot)
	}
	if len(BusyFrames) != 2 || BusyFrames[0] != Busy || Busy.Fallback != core.CursorWait || BusyFrameTime != 100*time.Millisecond {
		t.Errorf("busy: %d frames, %v each", len(BusyFrames), BusyFrameTime)
	}
}
