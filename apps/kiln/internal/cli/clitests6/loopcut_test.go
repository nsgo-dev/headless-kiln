package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestLoopCutCLICubeMiddleLoopJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	// The cube sits at y = 2, so -at selects in world space.
	xf := math3d.TransformIdentity()
	xf.Pos = math3d.Vec3{Y: 2}
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), xf)

	run := func(out string) climatops.LoopcutResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"loopcut", inPath, "-axis", "y", "-at", "2", "-cuts", "1", "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("kiln loopcut exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc climatops.LoopcutResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return doc
	}
	out1, out2 := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	doc := run(out1)
	if !doc.OK || doc.Command != "loopcut" || doc.Rings != 1 || doc.ClosedRings != 1 || doc.EdgesCut != 4 ||
		doc.VerticesBefore != 24 || doc.VerticesAfter != 32 || doc.TrianglesBefore != 12 || doc.TrianglesAfter != 20 {
		t.Fatalf("unexpected result %+v", doc)
	}
	run(out2)
	a, _ := os.ReadFile(out1)
	b, _ := os.ReadFile(out2)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("loopcut output is not deterministic")
	}

	sc, ds, err := climesh.LoadMeshInput(out1)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload: err=%v ds=%v", err, ds)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	if len(m.Positions) != 32 || len(m.Indices)/3 != 20 {
		t.Fatalf("reloaded verts=%d tris=%d", len(m.Positions), len(m.Indices)/3)
	}
	mid := 0
	for _, p := range m.Positions {
		if p.Y == 0 {
			mid++
		}
	}
	if mid != 8 {
		t.Fatalf("%d vertices on the local y=0 loop, want 8 (two per side face, seams kept)", mid)
	}
}

func TestLoopCutCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{inPath}, "needs -near"},
		{[]string{inPath, "-near", "0,0,0", "-axis", "y"}, "exclusive"},
		{[]string{inPath, "-near", "0,0"}, "-near"},
		{[]string{inPath, "-near", "0,0,0", "-at", "1"}, "-at needs -axis"},
		{[]string{inPath, "-axis", "w"}, "-axis"},
		{[]string{inPath, "-axis", "y", "-cuts", "0"}, "-cuts"},
		{[]string{inPath, "-axis", "y", "-slide", "2"}, "-slide"},
		{[]string{inPath, "-axis", "y", "-o", filepath.Join(dir, "x.txt")}, "-o"},
		{[]string{"-axis", "y"}, "one model"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"loopcut"}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: exit=%d stderr=%s, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"loopcut", inPath, "-axis", "y", "-at", "5", "-o", filepath.Join(dir, "o.glb")}, nil, &stdout, &stderr); code == clicore.ExitOK || !strings.Contains(stderr.String(), "no quad edge crosses") {
		t.Fatalf("plane missing the mesh: exit=%d stderr=%s", code, stderr.String())
	}
}

func TestLoopCutCLIOffsetSharpThenSubdiv(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())
	run := func(out string) climatops.LoopcutResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"loopcut", inPath, "-offset-sharp", "0.05", "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("kiln loopcut -offset-sharp exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc climatops.LoopcutResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return doc
	}
	out1, out2 := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	doc := run(out1)
	if !doc.OK || doc.Rings != 3 || doc.ClosedRings != 3 || doc.EdgesCut != 12 || doc.SharpEdges != 12 || doc.Offset != 0.05 || doc.TrianglesAfter != 108 {
		t.Fatalf("unexpected result %+v", doc)
	}
	run(out2)
	a, _ := os.ReadFile(out1)
	b, _ := os.ReadFile(out2)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("loopcut -offset-sharp output is not deterministic")
	}

	var stdout, stderr bytes.Buffer
	sub := filepath.Join(dir, "sub.glb")
	if code := cliassetgraph.Run([]string{"subdiv", out1, "-scheme", "catmull", "-levels", "2", "-o", sub}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln subdiv exit=%d stderr=%s", code, stderr.String())
	}
	sc, ds, err := climesh.LoadMeshInput(sub)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload: err=%v ds=%v", err, ds)
	}
	// The vertex nearest each corner stays within the holding distance's reach.
	m := sc.Built.Drawables[0].Parts[0].Mesh
	best := 1.0
	for _, p := range m.Positions {
		dx, dy, dz := float64(p.X)-0.5, float64(p.Y)-0.5, float64(p.Z)-0.5
		best = min(best, dx*dx+dy*dy+dz*dz)
	}
	if best > 0.075*0.075 {
		t.Fatalf("subdivided held corner is %v from the cube corner", math.Sqrt(best))
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-offset-sharp", "0"}, "positive"},
		{[]string{"-offset-sharp", "0.1", "-axis", "y"}, "-axis does not apply"},
		{[]string{"-offset-sharp", "0.1", "-cuts", "2"}, "-cuts does not apply"},
		{[]string{"-offset-sharp", "0.1", "-sharp-angle", "0"}, "-sharp-angle"},
		{[]string{"-seams"}, "need -offset-sharp"},
	} {
		stdout.Reset()
		stderr.Reset()
		code := cliassetgraph.Run(append([]string{"loopcut", inPath}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: exit=%d stderr=%s, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}
