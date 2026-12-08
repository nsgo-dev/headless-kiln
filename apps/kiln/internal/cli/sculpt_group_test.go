package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// groupedSculpt is a rigged body with a group of three fins that blend softly into each other and meet the body with a crisp seam, a mirrored group of arm parts, and a mouth carved by a subtract group of two spheres that paints its cut.
const groupedSculpt = `version: 1
name: finned
resolution: 64
smoothness: 0.04
mirror: x
color: '#6e8c78'
bones:
  - name: body
    head: [0, 0.2, 0]
    tail: [0, 0.8, 0]
  - name: fin
    parent: body
    head: [0, 0.7, -0.1]
    tail: [0, 0.95, -0.25]
groups:
  - name: fins
    k: 0
    colorBlend: 0.005
  - name: arm
    k: 0.01
  - name: mouth
    op: subtract
    k: 0.01
primitives:
  - shape: ellipsoid
    pos: [0, 0.5, 0]
    radii: [0.25, 0.35, 0.25]
    mirror: false
    bone: body
  - shape: ellipsoid
    pos: [0, 0.8, -0.12]
    radii: [0.02, 0.12, 0.06]
    color: '#c03020'
    mirror: false
    group: fins
    bone: fin
  - shape: capsule
    a: [0.2, 0.5, 0]
    b: [0.35, 0.35, 0]
    radius: 0.05
    group: arm
  - shape: ellipsoid
    pos: [0, 0.75, -0.2]
    radii: [0.02, 0.1, 0.06]
    color: '#c03020'
    mirror: false
    group: fins
    k: 0.04
    bone: fin
  - shape: sphere
    pos: [0.35, 0.33, 0]
    radius: 0.06
    group: arm
    k: 0.03
  - shape: ellipsoid
    pos: [0, 0.68, -0.25]
    radii: [0.02, 0.08, 0.05]
    color: '#c03020'
    mirror: false
    group: fins
    k: 0.04
    bone: fin
  - shape: sphere
    pos: [0.05, 0.6, 0.24]
    radius: 0.04
    group: mouth
    color: '#301010'
  - shape: sphere
    pos: [-0.05, 0.6, 0.24]
    radius: 0.04
    mirror: false
    group: mouth
    k: 0.02
    color: '#301010'
`

// TestSculptGroupsDeterministic checks that kiln sculpt turns a sculpt with blend groups into one watertight skinned mesh without warnings, and that two runs write the same .glb bytes.
func TestSculptGroupsDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "finned.sculpt.yaml")
	writeFile(t, in, groupedSculpt)
	var outs [][]byte
	for run := range 2 {
		out := filepath.Join(dir, []string{"a.glb", "b.glb"}[run])
		code, st, stderr := runCapture(t, "sculpt", in, "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
		}
		var sr sculptResult
		decodeOne(t, st, &sr)
		if topo, ok := sr.Topology["finned"]; !ok || !topo.Watertight {
			t.Fatalf("topology = %+v, want a watertight mesh", sr.Topology)
		}
		for _, d := range sr.Diagnostics {
			if d.Severity != diag.Info {
				t.Errorf("unexpected %s", d.String())
			}
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, b)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs of the same grouped sculpt wrote different .glb bytes")
	}
}
