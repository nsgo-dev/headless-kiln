package movelist_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/framedata"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/movelist"
)

// TestCrossCheck matches the sample's moves to a framedata report by clip name and reports the rest both ways, at their lines.
func TestCrossCheck(t *testing.T) {
	for _, file := range []string{"sample.movelist.yaml", "sample.movelist.txt"} {
		data, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		f, err := movelist.Parse(file, data, filepath.Ext(file) == ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		f.Moves[1].Clip = "low-kick"
		rep := framedata.Report{FPS: 60, Moves: []framedata.Move{
			{Clip: "fireball", Frames: 40, Startup: 12, Active: 3, Recovery: 25},
			{Clip: "Dragon_Punch", Frames: 50, Startup: 3, Active: 10, Recovery: 37},
			{Clip: "low_kick", Frames: 20, Startup: 5, Active: 2, Recovery: 13},
			{Clip: "uppercut", Frames: 30, Startup: 6, Active: 4, Recovery: 20},
		}}
		repData, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		back, err := movelist.ReadFramedata(repData)
		if err != nil {
			t.Fatal(err)
		}
		frames, ds := f.CrossCheck(back, file, data, "rig.framedata.json", repData)
		if frames[4] == nil || *frames[4] != (movelist.Frames{Clip: "fireball", Startup: 12, Active: 3, Recovery: 25}) || frames[3] == nil || frames[3].Clip != "Dragon_Punch" || frames[1] == nil || frames[0] != nil {
			t.Errorf("%s: frames %v", file, frames)
		}
		var missing, unused []string
		for _, d := range ds {
			if d.Severity != diag.Warning || d.Line == 0 {
				t.Errorf("%s: %s", file, d.String())
			}
			switch d.Code {
			case diag.CodeMovelistNoFramedata:
				missing = append(missing, d.Object)
			case diag.CodeMovelistFramedataUnused:
				unused = append(unused, d.Object)
				if d.File != "rig.framedata.json" || d.Field != "moves[3]" {
					t.Errorf("%s: unused clip at %s %s", file, d.File, d.Field)
				}
			}
		}
		if want := []string{"Punch", "Slash", "Super", "Sonic Boom", "Flash Kick", "Forward Dash", "Throw"}; !slices.Equal(missing, want) {
			t.Errorf("%s: moves without frame data %v, want %v", file, missing, want)
		}
		if !slices.Equal(unused, []string{"uppercut"}) {
			t.Errorf("%s: unused clips %v", file, unused)
		}
	}
	if _, err := movelist.ReadFramedata([]byte("[1, 2]")); err == nil {
		t.Error("ReadFramedata reads a list")
	}
	for in, want := range map[string]string{"Heavy Punch": "heavy_punch", "heavy-punch": "heavy_punch", " 2K (close) ": "2k_close", "HADOKEN": "hadoken"} {
		if got := movelist.ClipKey(in); got != want {
			t.Errorf("ClipKey(%q) = %q, want %q", in, got, want)
		}
	}
}
