package mediatrimsheet

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestFlipbookEnergyGoldens holds shockwave and portal to the pictures the catalog's former flipbook generator made of the same options.
func TestFlipbookEnergyGoldens(t *testing.T) {
	for name, o := range map[string]FlipbookOptions{
		"shockwave":        {Effect: FlipbookShockwave},
		"shockwave-orange": {Effect: FlipbookShockwave, Seed: 9, Color: "#ff8822"},
		"portal":           {Effect: FlipbookPortal, Loop: true},
		"portal-green":     {Effect: FlipbookPortal, Loop: true, Seed: 9, Color: "#22dd66"},
	} {
		o.Cols, o.Rows, o.CellSize = 4, 2, 16
		res, err := RenderFlipbook(o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "flipbook-"+name+".png"), res.Color, gametest.GoldenTolerance{Channel: 1})
	}
}

// TestFlipbookEnergySingleFrame holds a sheet of one frame to show the effect, looping or not.
func TestFlipbookEnergySingleFrame(t *testing.T) {
	for _, effect := range []FlipbookEffect{FlipbookShockwave, FlipbookPortal} {
		for _, loop := range []bool{false, true} {
			res, err := RenderFlipbook(FlipbookOptions{Effect: effect, Cols: 1, Rows: 1, CellSize: 16, Loop: loop})
			if err != nil {
				t.Fatalf("%s: %v", effect, err)
			}
			if res.VisibleFrames != 1 {
				t.Errorf("one frame of %s with loop %t is empty", effect, loop)
			}
		}
	}
}

// TestFlipbookEnergyLoop holds a looping shockwave to end empty, so the next wave starts from nothing.
func TestFlipbookEnergyLoop(t *testing.T) {
	e := newEnergyEffect(FlipbookShockwave, rgb3{}, false, 1)
	for _, u := range []float64{0.5, 0.7, 0.9} {
		if _, _, _, a, _ := e.pixel(u, 0.5, 1, true); a != 0 {
			t.Errorf("alpha at u %v is %v once a looping wave is over, want 0", u, a)
		}
	}
}
