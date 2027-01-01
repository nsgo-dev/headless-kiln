package clitest4

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

// poseBakeWorld bakes clip walk of in at time at with pose bake and returns every world-space vertex coordinate.
func PoseBakeWorld(t *testing.T, dir, in string, at float64) []float32 {
	t.Helper()
	out := filepath.Join(dir, fmt.Sprintf("%s.%g.static.glb", filepath.Base(in), at))
	if code, _, stderr := clitest1.RunCapture(t, "pose", "bake", in, "-clip", "walk", "-t", fmt.Sprint(at), "-recalc-tangents=false", "-o", out); code != clicore.ExitOK {
		t.Fatalf("pose bake %s: exit %d\n%s", in, code, stderr)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pos []float32
	for _, n := range doc.Nodes {
		if n.Mesh < 0 {
			continue
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for _, v := range p.Positions {
				w := n.WorldMatrix.TransformPoint(v)
				pos = append(pos, w.X, w.Y, w.Z)
			}
		}
	}
	return pos
}
