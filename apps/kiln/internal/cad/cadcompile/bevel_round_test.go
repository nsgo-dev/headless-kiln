package cadcompile

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestBevelRoundedOutline bevels plates whose outlines have arcs at the width asked for: an arc's steps are no edges of their own, and the short edge between a convex and a concave arc, whose ends move the same way, holds nothing back.
func TestBevelRoundedOutline(t *testing.T) {
	grip := "[[-16, 14], [-20.8, -5.6], {fillet: 10}, [-26.7, -13.3], {fillet: 10}, [-25.9, -22.9], {fillet: 10}, [-31.8, -30.5], {fillet: 10}, [-30.9, -40.2], {fillet: 10}, [-36.8, -47.8], {fillet: 10}, [-36, -57.4], {fillet: 10}, [-41.9, -65.1], {fillet: 10}, [-43, -80], {fillet: 9}, [-80, -72], {fillet: 9}, [-66, -34], {fillet: 30}, [-55, -12], {fillet: 20}, [-57, 14]]"
	for name, c := range map[string]struct {
		profile string
		width   string
	}{
		"rounded plate":  {"{rect: [80, 50], radius: 10}", "4"},
		"one round":      {"[[0, 0], [40, 0], {fillet: 10}, [40, 80], [0, 80]]", "4"},
		"finger grooves": {grip, "8"},
	} {
		t.Run(name, func(t *testing.T) {
			src := "version: 1\nparts:\n  - {name: p, primitive: extrude2d, height: 28, profile: " + c.profile + ", ops: [{op: bevel, segments: 4, width: " + c.width + "}]}\n"
			asm, ds := compileSrc(t, src)
			if asm == nil || len(ds) != 0 {
				t.Fatalf("diagnostics: %+v", ds)
			}
			m := asm.Parts[0].Mesh
			if rep := m.CheckTopology(); !rep.Watertight || rep.Volume <= 0 {
				t.Fatalf("not a closed solid: %+v", rep)
			}
			if n, at := m.SelfIntersections(); n > 0 {
				t.Errorf("%d crossings, one at %v", n, at)
			}
		})
	}
	// A corner of 30 degrees or more is still an edge to bevel: an octagon's walls lose theirs, a 16-sided one's steps do not count.
	volume := func(sides int, ops string) float64 {
		var pts []string
		for i := range sides {
			s, c := math.Sincos(2 * math.Pi * float64(i) / float64(sides))
			pts = append(pts, fmt.Sprintf("[%.9f, %.9f]", 20*c, 20*s))
		}
		return solid(t, "{primitive: extrude2d, height: 10, profile: ["+strings.Join(pts, ", ")+"]"+ops+"}").Volume
	}
	rims := ", ops: [{op: bevel, width: 1, edges: {select: horizontal}}]"
	if all, rim := volume(8, ", ops: [{op: bevel, width: 1}]"), volume(8, rims); all >= rim*(1-1e-6) {
		t.Errorf("an octagon's corners keep their edges: volume %g, %g with only the rims bevelled", all, rim)
	}
	if all, rim := volume(16, ", ops: [{op: bevel, width: 1}]"), volume(16, rims); math.Abs(all-rim) > 1e-6*rim {
		t.Errorf("the steps of a round outline are bevelled: volume %g, %g with only the rims bevelled", all, rim)
	}
}
