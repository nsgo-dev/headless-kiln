package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
)

func TestLoopCutCLICubeMiddleLoopJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	// The cube sits at y = 2, so -at selects in world space.
	xf := math3d.TransformIdentity()
	xf.Pos = math3d.Vec3{Y: 2}
	writeTransformedTestGLB(t, inPath, "cube", makeCLISubdivCube(), xf)

	run := func(out string) loopcutResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := Run([]string{"loopcut", inPath, "-axis", "y", "-at", "2", "-cuts", "1", "-o", out, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln loopcut exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc loopcutResult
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

	sc, ds, err := loadMeshInput(out1)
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
	writeTransformedTestGLB(t, inPath, "cube", makeCLISubdivCube(), math3d.TransformIdentity())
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
		code := Run(append([]string{"loopcut"}, tc.args...), nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: exit=%d stderr=%s, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"loopcut", inPath, "-axis", "y", "-at", "5", "-o", filepath.Join(dir, "o.glb")}, nil, &stdout, &stderr); code == ExitOK || !strings.Contains(stderr.String(), "no quad edge crosses") {
		t.Fatalf("plane missing the mesh: exit=%d stderr=%s", code, stderr.String())
	}
}
