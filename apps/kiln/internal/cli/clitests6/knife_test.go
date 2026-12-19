package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func runKnifeCLI(t *testing.T, args ...string) climatops.KnifeResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"knife", "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc climatops.KnifeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestKnifeCLIHoleInWorldSpaceAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "floor.glb")
	// A floor scaled by 2 and moved to x in [3, 5]: outlines are in world x,z.
	clitest2.WriteTransformedTestGLB(t, in, "floor", clitest2.MakeCLISubdivFlatGrid(4, 4), math3d.Transform{
		Pos:   math3d.Vec3{X: 3},
		Rot:   math3d.QuatIdentity(),
		Scale: math3d.Vec3{X: 2, Y: 2, Z: 2},
	})

	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	args := []string{"-axis", "+y", "-circle", "4,1,0.5", "-keep", "outside", in}
	doc := runKnifeCLI(t, append([]string{"-o", a}, args...)...)
	if !doc.OK || doc.Outlines != 1 || doc.FacesCut == 0 || doc.EdgePoints == 0 || doc.Removed != doc.InsideTriangles || doc.Removed == 0 || doc.Unresolved != 0 {
		t.Fatalf("report = %+v", doc)
	}
	runKnifeCLI(t, append([]string{"-o", b}, args...)...)
	ab, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	bb, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ab, bb) {
		t.Fatal("output is not deterministic")
	}

	sc, ds, err := climesh.LoadMeshInput(a)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload: err=%v ds=%v", err, ds)
	}
	m := sc.Built.Drawables[0].Parts[0].Mesh
	var area float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		p0, p1, p2 := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		u, v := p1.Sub(p0), p2.Sub(p0)
		area += float64(u.Cross(v).Len()) / 2
	}
	// The 16-gon of world radius 0.5 is radius 0.25 in the mesh's own space.
	hole := 0.5 * 16 * 0.25 * 0.25 * math.Sin(2*math.Pi/16)
	if math.Abs(area-(1-hole)) > 1e-5 {
		t.Fatalf("area %.6f, want %.6f", area, 1-hole)
	}
}

func TestKnifeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, in, "grid", clitest2.MakeCLISubdivFlatGrid(1, 1), math3d.TransformIdentity())
	for _, args := range [][]string{
		{"knife", in},
		{"knife", "-outline", "0,0;1,0", in},
		{"knife", "-outline", "0,0;1,x;1,1", in},
		{"knife", "-circle", "0,0", in},
		{"knife", "-circle", "0,0,-1", in},
		{"knife", "-circle", "0,0,1,2", in},
		{"knife", "-circle", "0.5,0.5,0.2", "-axis", "w", in},
		{"knife", "-circle", "0.5,0.5,0.2", "-keep", "some", in},
		{"knife", "-circle", "0.5,0.5,0.2", "-o", filepath.Join(dir, "out.txt"), in},
		{"knife", "-circle", "0.5,0.5,0.2"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
