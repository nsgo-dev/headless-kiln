package clitests7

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// manBox returns an axis-aligned box with outward counter-clockwise faces, split per face like an exported glTF.
func manBox(c, half math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	faces := []struct{ n, u, v math3d.Vec3 }{
		{math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}},
		{math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}},
	}
	mul := func(a, b math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: a.X * b.X, Y: a.Y * b.Y, Z: a.Z * b.Z} }
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, s := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			p := f.n.Add(f.u.Scale(s[0])).Add(f.v.Scale(s[1]))
			m.Positions = append(m.Positions, c.Add(mul(p, half)))
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: (s[0] + 1) / 2, Y: (s[1] + 1) / 2})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func manMerge(ms ...render3d.Mesh) render3d.Mesh {
	var out render3d.Mesh
	for _, m := range ms {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, m.Positions...)
		out.Normals = append(out.Normals, m.Normals...)
		out.UVs = append(out.UVs, m.UVs...)
		for _, i := range m.Indices {
			out.Indices = append(out.Indices, base+i)
		}
	}
	return out
}

// manOctahedron has eight faces whose normals are acos(1/sqrt(3)), about 54.7 degrees, from the nearest of +y and -y.
func manOctahedron() render3d.Mesh {
	p := []math3d.Vec3{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}}
	m := render3d.Mesh{}
	tri := func(a, b, c int) {
		n := p[b].Sub(p[a]).Cross(p[c].Sub(p[a])).Norm()
		for _, i := range []int{a, b, c} {
			m.Positions = append(m.Positions, p[i])
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{})
		}
	}
	for _, y := range []int{2, 3} {
		ring := []int{0, 4, 1, 5}
		for i := range ring {
			a, b := ring[i], ring[(i+1)%len(ring)]
			if y == 3 {
				tri(a, b, y)
				continue
			}
			tri(b, a, y)
		}
	}
	return m
}

func runMeshAnalysis(t *testing.T, args ...string) (int, clipose.ManResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"meshanalysis", "-json"}, args...), nil, &stdout, &stderr)
	var doc clipose.ManResult
	if code != clicore.ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}

func TestMeshAnalysisBox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "box.glb")
	clitest2.MuvcWriteTestGLB(t, path, manBox(math3d.Vec3{}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}))
	code, doc, stderr := runMeshAnalysis(t, path, "-fail-on", "intersect,thickness,distortion")
	if code != clicore.ExitOK || !doc.OK || !doc.Pass {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc)
	}
	if len(doc.Parts) != 1 {
		t.Fatalf("parts = %d", len(doc.Parts))
	}
	p := doc.Parts[0]
	if p.Triangles != 12 || p.Intersect.Pairs != 0 || p.Intersect.Triangles != 0 {
		t.Fatalf("box intersects: %+v", p.Intersect)
	}
	if th := p.Thickness; th.Measured != 12 || math.Abs(th.Min-1) > 1e-6 || math.Abs(th.Max-1) > 1e-6 || th.Flagged != 0 {
		t.Fatalf("box thickness %+v", th)
	}
	if o := p.Overhang; o.Flagged != 2 || math.Abs(o.Area-1) > 1e-6 || *o.Worst > 1e-6 || math.Abs(o.At[1]+0.5) > 1e-6 {
		t.Fatalf("box overhang %+v", o)
	}
	if d := p.Distortion; d.Flagged != 0 || d.Max > 1e-6 {
		t.Fatalf("box distortion %+v", d)
	}
	// Twelve 90-degree box edges and six flat face diagonals.
	if s := p.Sharp; s.Measured != 18 || s.Flagged != 12 || math.Abs(*s.Worst-90) > 1e-6 {
		t.Fatalf("box sharp %+v", s)
	}
}

func TestMeshAnalysisIntersectingBoxes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "two.glb")
	h := math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
	clitest2.MuvcWriteTestGLB(t, path, manMerge(manBox(math3d.Vec3{}, h), manBox(math3d.Vec3{X: 0.3, Y: 0.2, Z: 0.1}, h)))
	code, doc, _ := runMeshAnalysis(t, path, "-analyses", "intersect", "-fail-on", "intersect")
	if code != clicore.ExitFailed || doc.OK || doc.Pass || len(doc.Violations) != 1 {
		t.Fatalf("exit %d, doc %+v", code, doc)
	}
	in := doc.Parts[0].Intersect
	if in.Pairs == 0 || in.Triangles == 0 || len(in.Points) == 0 || doc.Flagged["intersect"] != in.Pairs {
		t.Fatalf("intersect %+v", in)
	}
	for _, pt := range in.Points {
		// Every crossing lies where the two boxes overlap.
		if pt[0] < -0.2-1e-6 || pt[0] > 0.5+1e-6 || pt[1] < -0.3-1e-6 || pt[1] > 0.5+1e-6 || pt[2] < -0.4-1e-6 || pt[2] > 0.5+1e-6 {
			t.Fatalf("point %v outside the overlap", pt)
		}
	}
	if doc.Parts[0].Thickness != nil {
		t.Fatalf("thickness ran though not selected")
	}
}

func TestMeshAnalysisThinWall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wall.glb")
	clitest2.MuvcWriteTestGLB(t, path, manBox(math3d.Vec3{}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.01}))
	code, doc, stderr := runMeshAnalysis(t, path, "-analyses", "thickness", "-thickness-max", "0.05", "-thickness-samples", "4")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	th := doc.Parts[0].Thickness
	// The two big faces are 0.02 m apart; the rims of the wall are a metre across.
	if th.Flagged != 4 || math.Abs(*th.Worst-0.02) > 1e-6 || math.Abs(th.Area-2) > 1e-6 || math.Abs(th.Max-1) > 1e-6 {
		t.Fatalf("thin wall %+v", th)
	}
}

func TestMeshAnalysisOverhangOctahedron(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oct.glb")
	clitest2.MuvcWriteTestGLB(t, path, manOctahedron())
	want := math.Acos(1/math.Sqrt(3)) * 180 / math.Pi
	for _, tc := range []struct {
		max     string
		flagged int
	}{{"45", 0}, {"60", 4}, {"180", 8}} {
		_, doc, _ := runMeshAnalysis(t, path, "-analyses", "overhang", "-overhang-max", tc.max)
		o := doc.Parts[0].Overhang
		if o.Flagged != tc.flagged || math.Abs(o.Min-want) > 1e-4 || math.Abs(o.Max-(180-want)) > 1e-4 {
			t.Fatalf("max %s: %+v, want %d flagged from %.4f", tc.max, o, tc.flagged, want)
		}
	}
	_, doc, _ := runMeshAnalysis(t, path, "-analyses", "overhang", "-axis", "+y", "-overhang-max", "60")
	if o := doc.Parts[0].Overhang; o.Flagged != 4 || o.At[1] <= 0 {
		t.Fatalf("+y axis %+v", o)
	}
}

func TestMeshAnalysisDistortion(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 1}, {X: 1, Y: 0.3, Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}
	path := filepath.Join(t.TempDir(), "bent.glb")
	clitest2.MuvcWriteTestGLB(t, path, m)
	_, doc, _ := runMeshAnalysis(t, path, "-analyses", "distortion")
	if d := doc.Parts[0].Distortion; d.Flagged != 2 || *d.Worst < 5 || *d.Worst > 45 {
		t.Fatalf("bent quad %+v", d)
	}
}

func TestMeshAnalysisDeterministicPreview(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "two.glb")
	h := math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
	clitest2.MuvcWriteTestGLB(t, path, manMerge(manBox(math3d.Vec3{}, h), manBox(math3d.Vec3{X: 0.3, Y: 0.2, Z: 0.1}, h)))
	var outs [2][]byte
	var pngs [2][]byte
	for i := range outs {
		png := filepath.Join(dir, "p.png")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"meshanalysis", "-json", "-o", png, "-show", "intersect", "-size", "64x36", path}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		outs[i] = stdout.Bytes()
		b, err := os.ReadFile(png)
		if err != nil {
			t.Fatal(err)
		}
		pngs[i] = b
	}
	if !bytes.Equal(outs[0], outs[1]) || !bytes.Equal(pngs[0], pngs[1]) {
		t.Fatal("meshanalysis is not deterministic")
	}
	got := clitest1.ReadPNG(t, filepath.Join(dir, "p.png"))
	goldenPath := filepath.Join("testdata", "golden", "meshanalysis-intersect.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(goldenPath, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, goldenPath, got, clitest1.PixelTolerance)
}

func TestMeshAnalysisUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "box.glb")
	clitest2.MuvcWriteTestGLB(t, path, manBox(math3d.Vec3{}, math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}))
	for _, args := range [][]string{
		{},
		{path, path},
		{"-analyses", "wobble", path},
		{"-analyses", "", path},
		{"-analyses", "overhang", "-fail-on", "sharp", path},
		{"-axis", "up", path},
		{"-overhang-max", "200", path},
		{"-thickness-min", "0.2", "-thickness-max", "0.1", path},
		{"-thickness-samples", "0", path},
		{"-show", "sharp", path},
		{"-o", "x.png", "-analyses", "overhang", "-show", "sharp", path},
		{"-o", "x.png", "-el", "95", path},
		{"-o", "x.png", "-size", "8x8", path},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"meshanalysis"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, strings.TrimSpace(stderr.String()))
		}
	}
	code, doc, _ := runMeshAnalysis(t, filepath.Join(t.TempDir(), "missing.glb"))
	if code != clicore.ExitFailed || doc.OK || doc.Error == "" {
		t.Fatalf("missing input: exit %d %+v", code, doc)
	}
}
