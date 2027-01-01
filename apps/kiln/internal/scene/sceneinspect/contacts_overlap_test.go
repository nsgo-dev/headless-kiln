package sceneinspect_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestContactsOverlap holds that check finds two things that stand side by side and cut into each other, and that the move it suggests parts them without a new finding.
func TestContactsOverlap(t *testing.T) {
	codes := []string{diag.CodeFloatingPart, diag.CodeSunkPart, diag.CodeInWall, diag.CodeOverlap}
	check := func(room map[string]thing) []diag.Diagnostic {
		t.Helper()
		return inspectFrom(t, room, `"y": 1.5, posZ: 7`, codes...)
	}
	if ds := check(study()); len(ds) > 0 {
		t.Fatalf("a room in order, with a chair under the desk: %v", ds)
	}
	sofa := thing{at: [3]float32{1.2, 0, 1}, boxes: [][6]float32{{0, .2, 0, 1.8, .4, .8}, {0, .6, .3, 1.8, .5, .2}, {-.8, .5, 0, .2, .3, .8}, {.8, .5, 0, .2, .3, .8}}}
	table := func(x, z float32) thing {
		return thing{at: [3]float32{x, 0, z}, boxes: [][6]float32{{0, .5, 0, .6, .04, .6}, {-.25, .24, -.25, .05, .48, .05}, {.25, .24, -.25, .05, .48, .05}, {-.25, .24, .25, .05, .48, .05}, {.25, .24, .25, .05, .48, .05}}}
	}
	for _, tc := range []struct {
		name string
		x, z float32
		says string
	}{
		{"beside", 0, 1, ""},
		{"in the arm", .1, 1, `"table" cuts 0.1 m into "sofa"`},
		{"in front", 1.2, .25, ""},
	} {
		room := study()
		room["sofa"], room["table"] = sofa, table(tc.x, tc.z)
		ds := check(room)
		if tc.says == "" {
			if len(ds) > 0 {
				t.Errorf("%s: %v", tc.name, ds)
			}
			continue
		}
		if len(ds) != 1 || ds[0].Code != diag.CodeOverlap || !strings.Contains(ds[0].Message, tc.says) || ds[0].Suggest == nil {
			t.Fatalf("%s: %v, want %q", tc.name, ds, tc.says)
		}
		th := room[ds[0].Suggest.Object]
		for i, v := range ds[0].Suggest.PosDelta {
			th.at[i] += v
		}
		room[ds[0].Suggest.Object] = th
		if ds := check(room); len(ds) > 0 {
			t.Errorf("%s, after the suggested move: %v", tc.name, ds)
		}
	}

	for name, more := range map[string]map[string]thing{
		"a rug under the sofa":         {"rug": {at: [3]float32{1.2, 0, 1}, boxes: [][6]float32{{0, .05, 0, 1.6, .1, 1}, {0, .02, .6, 1.6, .04, .1}, {0, .02, -.6, 1.6, .04, .1}}}},
		"a plant that leans over it":   {"plant": {at: [3]float32{.1, 0, 1}, boxes: [][6]float32{{0, .2, 0, .2, .4, .2}, {0, .6, 0, .8, .5, .8}, {0, .9, 0, .5, .3, .5}}}},
		"a table in it, meant":         {"table": {at: [3]float32{.1, 0, 1}, extra: "        groups: [placed-on-purpose]\n", boxes: table(0, 0).boxes}},
		"a shelf board held by it":     {"tray": {at: [3]float32{1.2, .3, .6}, boxes: [][6]float32{{0, .05, 0, .4, .04, .4}, {0, .09, -.18, .4, .04, .04}, {0, .09, .18, .4, .04, .04}}}},
		"a table in it, but of blocks": {"block": {at: [3]float32{.1, 0, 1}, boxes: table(0, 0).boxes[:1]}},
	} {
		room := study()
		room["sofa"] = sofa
		maps.Copy(room, more)
		for _, d := range check(room) {
			if d.Code == diag.CodeOverlap {
				t.Errorf("%s: %v", name, d)
			}
		}
	}
}
