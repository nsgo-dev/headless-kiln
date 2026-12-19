package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestArrayCLIFitLengthAndCaps(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rail.glb")
	capPath := filepath.Join(dir, "post.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "rail", clitest1.MakeCLIUnitBox(), math3d.TransformIdentity())
	clitest2.WriteTransformedTestGLB(t, capPath, "post", clitest1.MakeCLIUnitBox(), math3d.Transform{Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 2, Z: 1}})

	run := func(out string) cliassetgraph.ArrayResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"array", inPath, "-fit-length", "3.5", "-start-cap", capPath, "-end-cap", capPath, "-merge", "0.001", "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc cliassetgraph.ArrayResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	doc := run(a)
	run(b)
	// A 1 m step fits 4 copies in 3.5 m; the posts add one step on each side.
	if doc.Copies != 4 || doc.Caps != 2 || doc.Bounds == nil {
		t.Fatalf("report = %+v, want 4 copies and 2 caps", doc.MeshArrayReport)
	}
	if math.Abs(doc.Bounds.Min[0]+1.5) > 1e-4 || math.Abs(doc.Bounds.Max[0]-4.5) > 1e-4 || math.Abs(doc.Bounds.Size[1]-2) > 1e-4 {
		t.Fatalf("bounds = %+v, want x -1.5..4.5 and height 2", doc.Bounds)
	}
	ba, _ := os.ReadFile(a)
	bb, _ := os.ReadFile(b)
	if len(ba) == 0 || !bytes.Equal(ba, bb) {
		t.Fatal("repeated runs should write byte-identical GLBs")
	}

	for _, args := range [][]string{
		{"-fit-length", "2", "-count", "3"},
		{"-fit-length", "0"},
		{"-fit-length", "2", "-mode", "radial"},
		{"-start-cap", capPath, "-mode", "grid"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"array", inPath}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit=%d, want usage error", args, code)
		}
	}
}
