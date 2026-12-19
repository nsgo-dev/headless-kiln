package clitests9

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// paintOpSculpt is a body with a mirrored blush on its sides and a second paint far off the surface.
const paintOpSculpt = `version: 1
name: blushed
resolution: 32
smoothness: 0.04
mirror: x
color: '#f0e0c0'
primitives:
  - shape: sphere
    pos: [0, 0.5, 0]
    radius: 0.3
  - shape: ellipsoid
    op: paint
    pos: [0.3, 0.5, 0]
    radii: [0.08, 0.06, 0.08]
    colorBlend: 0.03
    color: '#e07070'
  - shape: sphere
    op: paint
    pos: [0, 2, 0]
    radius: 0.1
    color: '#202020'
`

// TestSculptPaintJSON checks that kiln sculpt -json reports each paint primitive's painted vertex count and warns sculpt-paint-unused on the line of the one that misses the surface.
func TestSculptPaintJSON(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "blushed.sculpt.yaml")
	clitest2.WriteFile(t, in, paintOpSculpt)
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "blushed.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	if len(sr.Paints) != 2 || sr.Paints[0].Primitive != 1 || sr.Paints[0].Vertices == 0 || sr.Paints[1].Primitive != 2 || sr.Paints[1].Vertices != 0 {
		t.Errorf("paints = %+v, want primitive 1 colouring vertices and primitive 2 none", sr.Paints)
	}
	if !sr.VertexColors {
		t.Error("vertexColors is false, want the blush as vertex colours")
	}
	var unused []diag.Diagnostic
	for _, d := range sr.Diagnostics {
		if d.Code == diag.CodeSculptPaintUnused {
			unused = append(unused, d)
		}
	}
	if len(unused) != 1 || unused[0].Line != 17 || unused[0].Field != "primitives[2]" {
		t.Errorf("sculpt-paint-unused diagnostics %v, want one on primitives[2], line 17", unused)
	}
}
