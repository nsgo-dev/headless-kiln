package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestQuadRemeshCLICubeObjQuadsGLBAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, in, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())

	run := func(out string) clitintmask.QuadremeshResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"quadremesh", "-json", "-faces", "54", "-preserve-sharp", "-seed", "3", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
		}
		var doc clitintmask.QuadremeshResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	obj1, obj2 := filepath.Join(dir, "a", "q.obj"), filepath.Join(dir, "b", "q.obj")
	doc := run(obj1)
	if !doc.OK || doc.Format != "obj" || doc.Faces != 54 || doc.Quads != 54 || doc.QuadRatio != 1 || doc.SharpEdges != 12 ||
		doc.BoundaryEdges != 0 || doc.Valence[3] != 8 || doc.MaxDistance > 1e-4 || !doc.UVsDropped || doc.Seed != 3 {
		t.Fatalf("report = %+v", doc)
	}
	run(obj2)
	a, _ := os.ReadFile(obj1)
	b, _ := os.ReadFile(obj2)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("OBJ output is not deterministic")
	}
	faces := 0
	for line := range strings.Lines(string(a)) {
		if f, ok := strings.CutPrefix(line, "f "); ok {
			faces++
			if n := len(strings.Fields(f)); n != 4 {
				t.Fatalf("face %q has %d corners, want 4", line, n)
			}
		}
	}
	if faces != 54 {
		t.Fatalf("OBJ has %d faces, want 54", faces)
	}

	glb1, glb2 := filepath.Join(dir, "c.glb"), filepath.Join(dir, "d.glb")
	if doc := run(glb1); doc.Format != "glb" || doc.Quads != 54 || doc.Bytes == 0 {
		t.Fatalf("GLB report = %+v", doc)
	}
	run(glb2)
	a, _ = os.ReadFile(glb1)
	b, _ = os.ReadFile(glb2)
	if !bytes.Equal(a, b) {
		t.Fatal("GLB output is not deterministic")
	}
	sc, ds, err := climesh.LoadMeshInput(glb1)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload GLB: err=%v ds=%v", err, ds)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	if len(m.Indices) != 3*108 || len(m.Positions) != 56 {
		t.Fatalf("reloaded GLB has %d triangles and %d vertices, want 108 and 56", len(m.Indices)/3, len(m.Positions))
	}
	// Each quad's triangles share its diagonal: triangle 2k starts with it and 2k+1 runs it backwards.
	for k := 0; k < 54; k++ {
		t0, t1 := m.Indices[6*k:6*k+3], m.Indices[6*k+3:6*k+6]
		if t0[0] != t1[1] || t0[1] != t1[0] {
			t.Fatalf("quad %d triangles %v %v do not share the leading diagonal", k, t0, t1)
		}
	}
}

func TestQuadRemeshCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cube.glb")
	clitest2.WriteTransformedTestGLB(t, in, "cube", clitest3.MakeCLISubdivCube(), math3d.TransformIdentity())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"quadremesh"}, "one model"},
		{[]string{"quadremesh", in, in}, "one model"},
		{[]string{"quadremesh", "-faces", "2", in}, "-faces"},
		{[]string{"quadremesh", "-faces", "100", "-edge-length", "0.1", in}, "exclusive"},
		{[]string{"quadremesh", "-edge-length", "-1", in}, "-edge-length"},
		{[]string{"quadremesh", "-sharp-angle", "180", in}, "-sharp-angle"},
		{[]string{"quadremesh", "-smooth", "-1", in}, "-smooth"},
		{[]string{"quadremesh", "-o", filepath.Join(dir, "out.txt"), in}, "must end with"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: exit %d stderr %q, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}
