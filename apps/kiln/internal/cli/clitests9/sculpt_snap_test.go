package clitests9

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// snapSculpt is a body with an eye snapped half sunk into it and a spine whose point misses the body along its dir.
const snapSculpt = `version: 1
name: snapped
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0.5, 0]
    radius: 0.3
  - shape: sphere
    pos: [0.1, 0.6, 0.5]
    radius: 0.04
    snap: {gap: -0.02, dir: [0, 0, -1]}
`

// TestSculptSnapJSON checks that kiln sculpt -json lists each snapped anchor with its field path, resolved position and distance moved, and that a snap with no root is an error on the snap's line.
func TestSculptSnapJSON(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "snapped.sculpt.yaml")
	clitest2.WriteFile(t, in, snapSculpt)
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "snapped.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	if len(sr.Snaps) != 1 || sr.Snaps[0].Field != "primitives[1].pos" {
		t.Fatalf("snaps = %+v", sr.Snaps)
	}
	p := sr.Snaps[0].Pos
	if d := math.Sqrt(p[0]*p[0]+(p[1]-0.5)*(p[1]-0.5)+p[2]*p[2]) - 0.3; math.Abs(d+0.02) > 1e-6 || p[0] != 0.1 || p[1] != 0.6 {
		t.Errorf("snapped to %v, %.9f m from the surface, want -0.02 straight back along z", p, d)
	}
	if want := 0.5 - p[2]; math.Abs(sr.Snaps[0].Moved-want) > 1e-9 {
		t.Errorf("moved = %v, want %v", sr.Snaps[0].Moved, want)
	}

	clitest2.WriteFile(t, in, snapSculpt+"  - shape: sphere\n    pos: [0, 0.5, 0.6]\n    radius: 0.02\n    snap: {dir: [0, 0, 1], mode: inside}\n")
	code, st, _ = clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "snapped.glb"), "-json")
	if code == clicore.ExitOK {
		t.Fatal("kiln sculpt accepted a snap that finds no surface")
	}
	sr = clicore.SculptResult{}
	clitest1.DecodeOne(t, st, &sr)
	if len(sr.Diagnostics) != 1 || sr.Diagnostics[0].Severity != diag.Error || sr.Diagnostics[0].Line != 15 || sr.Diagnostics[0].Field != "primitives[2].snap" || sr.Diagnostics[0].Fix == "" {
		t.Errorf("diagnostics %+v, want one error on primitives[2].snap, line 15, with a fix", sr.Diagnostics)
	}
}
