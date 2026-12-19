package animcore

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// TestIdleShiftAndBlink checks the idle's weight path loops and gathers before crossing, and a blink shuts and opens within a quarter second.
func TestIdleShiftAndBlink(t *testing.T) {
	if IdleShift(0) != IdleShift(1) || IdleShift(0.12) <= IdleShift(0) || IdleShift(0.36) != -1 {
		t.Errorf("idleShift: %g %g %g %g", IdleShift(0), IdleShift(0.12), IdleShift(0.36), IdleShift(1))
	}
	if BlinkAt(0.09, []float64{0}) != 1 || BlinkAt(0.25, []float64{0}) != 0 || BlinkAt(-0.01, []float64{0}) != 0 {
		t.Error("blinkAt does not shut at 0.09 s and open by 0.25 s")
	}
	if y, _ := GazeAt(1, []Fixation{{0, 0, 0}, {0.5, 10, 0}}); math.Abs(y-10*math.Pi/180) > 1e-9 {
		t.Errorf("gazeAt held %g", y)
	}
}

func TestRetargetEventBetweenFrames(t *testing.T) {
	clip := &anim3d.Clip{Events: []anim3d.ClipEvent{
		{Time: .127, Name: "footstep", Payload: "right", Data: map[string]any{"surface": "slate"}},
		{Time: .127, Name: "accent"},
	}}
	got := GlbAnimation(clip, -1).Events
	if len(got) != 2 || got[0].Time != .127 || got[0].Name != "footstep" || got[0].Payload != "right" || got[0].Data["surface"] != "slate" || got[1].Name != "accent" {
		t.Fatalf("event order, timing or data changed: %+v", got)
	}
}
