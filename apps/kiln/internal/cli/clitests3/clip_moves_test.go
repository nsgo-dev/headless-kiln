package clitests3

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// TestClipMoves bakes each swim, tread, crawl, prone, carry, push and pull clip onto a rigged humanoid with its contact events and report.
func TestClipMoves(t *testing.T) {
	rig := traversalRig(t)
	for _, tc := range []struct {
		args   []string
		events []string
		travel bool
	}{
		{[]string{"swim", "-water-height", "1.2"}, []string{"stroke"}, true},
		{[]string{"swim", "-stroke", "breaststroke", "-cycles", "2"}, []string{"stroke"}, true},
		{[]string{"tread"}, nil, false},
		{[]string{"crawl", "-travel-speed", "0.3"}, []string{"knee_plant", "hand_plant"}, true},
		{[]string{"prone", "-in-place"}, []string{"forearm_plant", "knee_plant"}, false},
		{[]string{"carry", "-load", "1"}, []string{"footstep"}, true},
		{[]string{"push", "-load", "0"}, []string{"footstep"}, true},
		{[]string{"pull"}, []string{"footstep"}, true},
	} {
		code, r := clitest3.ClipOn(t, rig, append(tc.args, "-springs", "off")...)
		if code != clicore.ExitOK || r.Gait == nil {
			t.Fatalf("clip %v: exit %d %s", tc.args, code, r.Error)
		}
		g := r.Gait
		if g.PlantError > 1e-3 || g.HandError > 1e-3 || g.Duration <= 0 {
			t.Errorf("clip %v report = %+v", tc.args, g)
		}
		if moved := math.Abs(g.Speed) > 0 && !g.InPlace; moved != tc.travel {
			t.Errorf("clip %v: travels %v (speed %g, in place %v), want %v", tc.args, moved, g.Speed, g.InPlace, tc.travel)
		}
		switch tc.args[0] {
		case "swim":
			if tc.args[1] == "-water-height" && math.Abs(g.WaterHeight-1.2) > 1e-9 {
				t.Errorf("clip %v: water height %g, want 1.2", tc.args, g.WaterHeight)
			}
		case "carry":
			if g.Load != 1 {
				t.Errorf("clip %v: load %g, want 1", tc.args, g.Load)
			}
		}
		var names []string
		for _, e := range glbClipEvents(t, rig, r.Clip) {
			if !slices.Contains(names, e.Name) {
				names = append(names, e.Name)
			}
		}
		for _, want := range tc.events {
			if !slices.Contains(names, want) {
				t.Errorf("clip %v: events %v lack %s", tc.args, names, want)
			}
		}
	}
}

func TestClipMoveFlags(t *testing.T) {
	rig := traversalRig(t)
	for _, tc := range []struct {
		args []string
		msg  string
	}{
		{[]string{"swim", "-stroke", "butterfly", rig}, "-stroke must be freestyle or breaststroke"},
		{[]string{"carry", "-load", "1.5", rig}, "-load must be 0 to 1"},
		{[]string{"tread", "-water-height", "-1", rig}, "-water-height must be finite and not negative"},
		{[]string{"swim", "-water-height", "0.3", rig}, "too shallow"},
		{[]string{"crawl", "-load", "0.5", rig}, "does not take -load"},
		{[]string{"tread", "-stroke", "breaststroke", rig}, "does not take -stroke"},
		{[]string{"push", "-water-height", "1", rig}, "does not take -water-height"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code == clicore.ExitOK || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant an error mentioning %q", tc.args, code, st, stderr, tc.msg)
		}
	}
}
