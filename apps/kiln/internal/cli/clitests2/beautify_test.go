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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// beautifyTestFan is a 16-gon inscribed in a 2:1 ellipse in XZ fan-triangulated from its first rim vertex; lift sets each rim vertex's height from its angle.
func beautifyTestFan(lift func(theta float64) float64) render3d.Mesh {
	const n = 16
	var m render3d.Mesh
	for i := range n {
		th := -2 * math.Pi * float64(i) / n
		x, z := 2*math.Cos(th), math.Sin(th)
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(lift(th)), Z: float32(z)})
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(x+2) / 4, Y: float32(z+1) / 2})
	}
	for i := 1; i+1 < n; i++ {
		m.Indices = append(m.Indices, 0, uint32(i), uint32(i+1))
	}
	return m
}

// beautifyTestTwistedGrid is a 4x4 grid of sheared cells split along their long diagonals on the saddle y = x*z, bent well beyond 5 degrees across every diagonal.
func beautifyTestTwistedGrid() render3d.Mesh {
	const n, h = 4, 0.5
	var m render3d.Mesh
	for iz := range n + 1 {
		for ix := range n + 1 {
			x, z := float32(ix)*h, float32(iz)*h
			m.Positions = append(m.Positions, math3d.Vec3{X: x + 0.6*z, Y: x * z, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		}
	}
	for iz := range n {
		for ix := range n {
			v00 := uint32(iz*(n+1) + ix)
			v10, v01 := v00+1, v00+n+1
			v11 := v01 + 1
			m.Indices = append(m.Indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return m
}

func runBeautifyCLI(t *testing.T, args ...string) cliassetgraph.BeautifyResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"beautify", "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliassetgraph.BeautifyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestBeautifyCLIFanDiscAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "disc.glb")
	clitest2.WriteTransformedTestGLB(t, in, "disc", beautifyTestFan(func(float64) float64 { return 0 }), math3d.TransformIdentity())

	for _, flags := range [][]string{nil, {"-shortest-diagonal"}} {
		a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
		doc := runBeautifyCLI(t, append(flags, "-o", a, in)...)
		want := "beauty"
		if flags != nil {
			want = "shortest"
		}
		if !doc.OK || string(doc.Method) != want || doc.Flipped == 0 || doc.Triangles != 14 || doc.Vertices != 16 || doc.MeanMinAngleAfterDeg <= doc.MeanMinAngleBeforeDeg+1 {
			t.Fatalf("%v: report = %+v", flags, doc)
		}
		runBeautifyCLI(t, append(flags, "-o", b, in)...)
		ab, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		bb, err := os.ReadFile(b)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(ab, bb) {
			t.Fatalf("%v: output is not deterministic", flags)
		}

		sc, ds, err := climesh.LoadMeshInput(a)
		if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
			t.Fatalf("reload: err=%v ds=%v", err, ds)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		if len(m.Indices) != 42 || len(m.Positions) != 16 {
			t.Fatalf("%v: reloaded %d indices, %d vertices", flags, len(m.Indices), len(m.Positions))
		}
	}
}

func TestBeautifyCLICurvedBeyondAngleUnchanged(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "saddle.glb")
	clitest2.WriteTransformedTestGLB(t, in, "saddle", beautifyTestTwistedGrid(), math3d.TransformIdentity())

	out := filepath.Join(dir, "out.glb")
	doc := runBeautifyCLI(t, "-o", out, in)
	if !doc.OK || doc.Flipped != 0 || doc.Blocked.Angle == 0 {
		t.Fatalf("report = %+v", doc)
	}
	sc, _, err := climesh.LoadMeshInput(in)
	if err != nil || sc == nil {
		t.Fatal(err)
	}
	want, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("unflipped surface did not export byte for byte")
	}
}

func TestBeautifyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	clitest2.WriteTransformedTestGLB(t, in, "grid", clitest2.MakeCLISubdivFlatGrid(1, 1), math3d.TransformIdentity())
	for _, args := range [][]string{
		{"beautify"},
		{"beautify", in, in},
		{"beautify", "-angle", "-1", in},
		{"beautify", "-angle", "181", in},
		{"beautify", "-angle", "NaN", in},
		{"beautify", "-o", filepath.Join(dir, "out.txt"), in},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
