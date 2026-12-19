package clitests9

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// rotatedSculpt is a column turned upright by rot, a mirrored arm tilted up by rot, and a rotated ring cut through the column.
const rotatedSculpt = `version: 1
name: tilted
resolution: 48
smoothness: 0.03
mirror: x
primitives:
  - shape: box
    pos: [0, 0.5, 0]
    size: [1, 0.2, 0.2]
    rot: [0, 0, 1.5707963267948966]
    mirror: false
  - shape: ellipsoid
    pos: [0.3, 0.5, 0]
    radii: [0.25, 0.06, 0.06]
    rot: [0, 0, 0.6]
  - shape: torus
    op: subtract
    pos: [0, 0.8, 0]
    radius: 0.12
    tubeRadius: 0.03
    rot: [1.5707963267948966, 0, 0]
`

// TestSculptRotatedWatertight checks that kiln sculpt turns rotated primitives into one watertight mesh whose bounds follow the rotations: the column stands from y 0 to 1, and the mirrored arms reach out to x ±(0.3 + 0.25 cos 0.6) on both sides.
func TestSculptRotatedWatertight(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tilted.sculpt.yaml")
	clitest2.WriteFile(t, in, rotatedSculpt)
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "tilted.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	topo, ok := sr.Topology["tilted"]
	if !ok || !topo.Watertight {
		t.Fatalf("topology = %+v, want a watertight mesh", sr.Topology)
	}
	if sr.Bounds == nil {
		t.Fatal("no bounds reported")
	}
	lo, hi := sr.Bounds.Min, sr.Bounds.Max
	armTip := 0.3 + 0.25*math.Cos(0.6)
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"min y", lo[1], 0}, {"max y", hi[1], 1}, {"max x", hi[0], armTip}, {"min x", lo[0], -armTip}, {"max z", hi[2], 0.1},
	} {
		if math.Abs(c.got-c.want) > 0.03 {
			t.Errorf("%s = %v, want about %v (bounds %v to %v)", c.name, c.got, c.want, lo, hi)
		}
	}
	if math.Abs(lo[0]+hi[0]) > 1e-4 {
		t.Errorf("x bounds %v to %v are not symmetric about the mirror plane", lo[0], hi[0])
	}
}
