// Package nsgocheck compiles a Go file kiln cursor generated, kept as cursors_test.go beside its PNGs and refreshed by cursorset's TestGoFileMatchesNSGoCheck -update, against NSGo's real core package.
package nsgocheck

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestCursorsLoadInNSGo holds the generated values to what NSGo reads from them: each cursor has an image for displays of 1x, 2x and 3x that measures 16 points, the hotspots and fallbacks are the generator's, and only the busy cursor is animated, by itself, two frames of a tenth of a second for ever.
func TestCursorsLoadInNSGo(t *testing.T) {
	for name, c := range map[string]*core.CustomCursor{"arrow": Arrow, "resize-ew": ResizeEW, "busy": Busy} {
		if s := c.LogicalSize(); s.Width != 16 || s.Height != 16 {
			t.Errorf("%s measures %v points, want 16", name, s)
		}
		for k := 1; k <= 3; k++ {
			src, density := c.SelectSource(float32(k))
			if density != k || len(src.Data) == 0 {
				t.Errorf("%s has no image for a %dx display", name, k)
				continue
			}
			a, err := core.DecodeImageFrames(t.Context(), src.Data, core.DecodeImageOptions{})
			if err != nil {
				t.Errorf("%s at %dx: %v", name, k, err)
				continue
			}
			if a.Width != 16*k || a.Height != 16*k {
				t.Errorf("%s at %dx is %dx%d", name, k, a.Width, a.Height)
			}
			if c != Busy && len(a.Delays) != 1 || c == Busy && (len(a.Delays) != 2 || a.Plays != 0 || a.Delays[0] != 100*time.Millisecond || a.Delays[1] != 100*time.Millisecond) {
				t.Errorf("%s at %dx plays %d times at %v", name, k, a.Plays, a.Delays)
			}
		}
	}
	if Arrow.Hotspot != (core.Point{X: 2, Y: 0}) || Arrow.Fallback != core.CursorDefault {
		t.Errorf("arrow: %+v", Arrow.Hotspot)
	}
	if ResizeEW.Hotspot != (core.Point{X: 8, Y: 7}) || ResizeEW.Fallback != core.CursorColResize {
		t.Errorf("resize-ew: %+v", ResizeEW.Hotspot)
	}
	if Busy.Hotspot != (core.Point{X: 8, Y: 7}) || Busy.Fallback != core.CursorWait {
		t.Errorf("busy: %+v", Busy.Hotspot)
	}
}

// TestBusyCursorInAnApp sets the busy cursor on a view as an app does, without a timer or a frame of its own: the pointer over it shows the whole animation.
func TestBusyCursorInAnApp(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{TestID: "loading", Style: core.Style{Width: core.Pt(80), Height: core.Pt(80), CursorImage: Busy}}
	})
	app.Hover("id:loading")
	got := app.ActiveCursor()
	if got.Custom == nil || got.Fallback != core.CursorWait || got.Density == 0 {
		t.Fatalf("over the view the pointer is %+v", got)
	}
	if a, err := core.DecodeImageFrames(t.Context(), got.Source.Data, core.DecodeImageOptions{}); err != nil || len(a.Delays) != 2 {
		t.Errorf("the pointer shows %d frames (%v), want the animation", len(a.Delays), err)
	}
}
