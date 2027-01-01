package clitests7

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// objSphere appends to b a UV sphere of rings x segs quads around c with radius r, its vertices numbered from base+1, wound outward, with smooth normals and, when uv is set, UVs mapping longitude to u0..u1 and latitude to 0..1. It returns the number of vertices it added.
func objSphere(b *strings.Builder, base int, c [3]float64, r float64, rings, segs int, uv bool, u0, u1 float64) int {
	n := 0
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			nx, ny, nz := math.Sin(th)*math.Cos(ph), math.Cos(th), math.Sin(th)*math.Sin(ph)
			fmt.Fprintf(b, "v %g %g %g\nvn %g %g %g\n", c[0]+r*nx, c[1]+r*ny, c[2]+r*nz, nx, ny, nz)
			if uv {
				fmt.Fprintf(b, "vt %g %g\n", u0+(u1-u0)*float64(j)/float64(segs), 1-float64(i)/float64(rings))
			}
			n++
		}
	}
	at := func(i, j int) int { return base + i*(segs+1) + j + 1 }
	face := func(a, bb, c int) {
		if uv {
			fmt.Fprintf(b, "f %d/%d/%d %d/%d/%d %d/%d/%d\n", a, a, a, bb, bb, bb, c, c, c)
		} else {
			fmt.Fprintf(b, "f %d//%d %d//%d %d//%d\n", a, a, bb, bb, c, c)
		}
	}
	for i := range rings {
		for j := range segs {
			a, bb, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			if i > 0 {
				face(a, d, bb)
			}
			if i < rings-1 {
				face(bb, d, c)
			}
		}
	}
	return n
}

// objCutSphere is objSphere with UVs whose chart is cut along the two edges around every other vertex of every other ring, on the side of the higher segments: seams that end inside the chart, as an unfolding unwrapper leaves them, which decimation cannot close.
func objCutSphere(b *strings.Builder, base int, c [3]float64, r float64, rings, segs int, u0, u1 float64) int {
	type corner struct {
		i, j int
		cut  bool
	}
	ids := map[corner]int{}
	id := func(i, j int, cut bool) int {
		k := corner{i, j, cut && i%2 == 1 && j%2 == 0}
		if n, ok := ids[k]; ok {
			return n
		}
		th, ph := math.Pi*float64(i)/float64(rings), 2*math.Pi*float64(j%segs)/float64(segs)
		nx, ny, nz := math.Sin(th)*math.Cos(ph), math.Cos(th), math.Sin(th)*math.Sin(ph)
		v := 1 - float64(i)/float64(rings)
		if k.cut {
			v += 0.05
		}
		fmt.Fprintf(b, "v %g %g %g\nvn %g %g %g\nvt %g %g\n", c[0]+r*nx, c[1]+r*ny, c[2]+r*nz, nx, ny, nz, u0+(u1-u0)*float64(j)/float64(segs), v)
		ids[k] = base + len(ids) + 1
		return ids[k]
	}
	face := func(p, q, s int) { fmt.Fprintf(b, "f %d/%d/%d %d/%d/%d %d/%d/%d\n", p, p, p, q, q, q, s, s, s) }
	for i := range rings {
		for j := range segs {
			p, q, s, t := id(i, j, true), id(i+1, j, true), id(i+1, j+1, false), id(i, j+1, false)
			if i > 0 {
				face(p, t, q)
			}
			if i < rings-1 {
				face(q, t, s)
			}
		}
	}
	return len(ids)
}

func runMeshJSON(t *testing.T, args ...string) climesh.MeshResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"mesh"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("mesh %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc climesh.MeshResult
	clitest1.DecodeOne(t, stdout, &doc)
	return doc
}

// TestMeshCleanupGeneratorDebris holds -cleanup to dropping a speck floating off the model, a shell sealed inside it and a repeated triangle, and nothing of the model itself; and -cleanup hidden to dropping the sealed shell by visibility alone.
func TestMeshCleanupGeneratorDebris(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	n := objSphere(&b, 0, [3]float64{0, 1, 0}, 1, 16, 24, false, 0, 0)
	inner := objSphere(&b, n, [3]float64{0, 1, 0}, 0.3, 6, 8, false, 0, 0)
	objSphere(&b, n+inner, [3]float64{3, 1, 0}, 0.005, 3, 4, false, 0, 0)
	b.WriteString("f 26//26 27//27 51//51\n")
	in := filepath.Join(dir, "debris.obj")
	clitest2.WriteFile(t, in, b.String())
	outer := 24 + 14*24*2 + 24 // a 16-ring sphere: fans at both poles and two triangles per inner quad
	innerTris := 8 + 4*8*2 + 8
	specTris := 4 + 1*4*2 + 4

	doc := runMeshJSON(t, in, "-cleanup", "duplicates,islands,enclosed", "-o", filepath.Join(dir, "clean.glb"))
	c := doc.Cleanup
	if c == nil {
		t.Fatal("no cleanup report")
	}
	if c.Islands != 1 || c.IslandTriangles != specTris {
		t.Errorf("islands %d (%d triangles), want 1 (%d)", c.Islands, c.IslandTriangles, specTris)
	}
	if c.EnclosedShells != 1 || c.EnclosedTriangles != innerTris {
		t.Errorf("enclosed %d (%d triangles), want 1 (%d)", c.EnclosedShells, c.EnclosedTriangles, innerTris)
	}
	if c.DuplicateTriangles+c.DegenerateTriangles == 0 {
		t.Errorf("the repeated triangle was kept: %+v", c)
	}
	if c.ShellsAfter != 1 {
		t.Errorf("%d shells left, want the sphere alone", c.ShellsAfter)
	}
	if got := doc.AfterTriangles; got != outer {
		t.Errorf("%d triangles left, want the sphere's %d", got, outer)
	}

	hidden := runMeshJSON(t, in, "-cleanup", "hidden", "-o", filepath.Join(dir, "hidden.glb"))
	if got := hidden.Cleanup.HiddenTriangles; got != innerTris {
		t.Errorf("-cleanup hidden dropped %d triangles, want the sealed shell's %d", got, innerTris)
	}

	for _, bad := range [][]string{
		{in, "-cleanup", "everything"},
		{in, "-cleanup", "duplicates", "-min-island", "0.05"},
		{in, "-cleanup", "islands", "-min-island", "1.5"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"mesh"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("mesh %v: exit %d, want ExitUsage", bad, code)
		}
	}
}

// TestMeshFreeSeamsReachesBudget holds -free-seams to decimating spheres whose UV charts are full of cuts down to a budget plain decimation stops above, with every triangle's UVs inside one chart and where the source maps its corners.
func TestMeshFreeSeamsReachesBudget(t *testing.T) {
	dir := t.TempDir()
	// Eight spheres side by side, each its own chart of the texture: cuts that end inside it hold plain decimation. At a dozen triangles a sphere's corners stand a third of its radius out, so the spheres are far enough apart for a corner to name its own.
	const apart = 4
	var b strings.Builder
	b.WriteString("mtllib charts.mtl\nusemtl charts\n")
	base := 0
	for k := range 8 {
		base += objCutSphere(&b, base, [3]float64{float64(k) * apart, 1, 0}, 1, 12, 16, float64(k)/8+0.01, float64(k+1)/8-0.01)
	}
	in := filepath.Join(dir, "charts.obj")
	clitest2.WriteFile(t, in, b.String())
	// Only a texture makes plain decimation keep the charts.
	clitest2.WriteFile(t, filepath.Join(dir, "charts.mtl"), "newmtl charts\nmap_Kd charts.png\n")
	clitest2.WriteFile(t, filepath.Join(dir, "charts.png"), string(clitest1.GenPNG(t, color.RGBA{R: 200, G: 50, B: 50, A: 255})))
	plain := runMeshJSON(t, in, "-target-tris", "100", "-o", filepath.Join(dir, "plain.glb"))
	out := filepath.Join(dir, "free.glb")
	free := runMeshJSON(t, in, "-target-tris", "100", "-free-seams", "-o", out)
	if free.AfterTriangles >= plain.AfterTriangles {
		t.Errorf("-free-seams kept %d triangles, plain decimation %d", free.AfterTriangles, plain.AfterTriangles)
	}
	if free.Deviation == nil || free.Deviation.Max <= 0 {
		t.Fatalf("deviation %+v, want a measurement", free.Deviation)
	}
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("w", "w", "free.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load: %v %v", err, ds)
	}
	for _, d := range sc.Built.Drawables {
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			m := p.Mesh
			if len(m.UVs) != len(m.Positions) {
				t.Fatalf("%d UVs for %d vertices", len(m.UVs), len(m.Positions))
			}
			for i := 0; i+2 < len(m.Indices); i += 3 {
				chart := -1
				for k := range 3 {
					v := m.Indices[i+k]
					uv := m.UVs[v]
					c := int(math.Floor(float64(uv.X) * 8))
					if chart >= 0 && c != chart {
						t.Fatalf("triangle %d spans charts %d and %d", i/3, chart, c)
					}
					chart = c
					// Each sphere's chart is the one its centre names.
					x := wm.TransformPoint(m.Positions[v]).X
					if want := int(math.Round(float64(x) / apart)); want != c {
						t.Fatalf("a vertex of sphere %d takes UVs from chart %d", want, c)
					}
				}
			}
		}
	}
}

// TestMeshLODCountsAndReport holds -lods to triangle counts, the deviation of each level and the -report sheet.
func TestMeshLODCountsAndReport(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	objSphere(&b, 0, [3]float64{0, 1, 0}, 1, 24, 32, false, 0, 0)
	in := filepath.Join(dir, "ball.obj")
	clitest2.WriteFile(t, in, b.String())
	report := filepath.Join(dir, "report.png")
	doc := runMeshJSON(t, in, "-lods", "1000,400,100", "-report-out", report, "-o", filepath.Join(dir, "lods", "ball.glb"))
	if len(doc.LODs) != 3 {
		t.Fatalf("%d levels, want 3", len(doc.LODs))
	}
	for i, want := range []int{1000, 400} {
		lv := doc.LODs[i]
		if lv.Target != want || lv.Triangles < want-2 || lv.Triangles > want+2 {
			t.Errorf("lod%d: %d triangles for target %d, want %d", i, lv.Triangles, lv.Target, want)
		}
		if lv.Deviation == nil || lv.Deviation.Max <= 0 || lv.Deviation.MaxPercent <= 0 {
			t.Errorf("lod%d deviation %+v", i, lv.Deviation)
		}
	}
	if doc.LODs[1].Deviation.Max <= doc.LODs[0].Deviation.Max {
		t.Errorf("the coarser level deviates %g, no more than the finer %g", doc.LODs[1].Deviation.Max, doc.LODs[0].Deviation.Max)
	}
	if doc.Report != report {
		t.Errorf("report %q, want %q", doc.Report, report)
	}
	img := clitest1.ReadPNG(t, report)
	if w, h := img.Rect.Dx(), img.Rect.Dy(); w < 3*climesh.ReportTileW || h < 4*climesh.ReportTileH {
		t.Errorf("report is %dx%d, want 3 columns and 4 rows of %dx%d tiles", w, h, climesh.ReportTileW, climesh.ReportTileH)
	}

	for _, bad := range [][]string{
		{in, "-report-out", report, "-o", filepath.Join(dir, "x.glb")},
		{in, "-free-seams", "-o", filepath.Join(dir, "x.glb")},
		{in, "-lods", "400,1000", "-o", filepath.Join(dir, "y")},
		{in, "-lods", "0.5,abc", "-o", filepath.Join(dir, "y")},
		{in, "-lods", "1,0.5", "-keep-seams", "-o", filepath.Join(dir, "y.obj")},
		{in, "-lods", "1,0.5", "-keep-seams", "-free-seams", "-o", filepath.Join(dir, "y.glb")},
		{in, "-keep-seams", "-o", filepath.Join(dir, "y.glb")},
		{in, "-lods", "1,0.5", "-lod-layout", "siblings", "-o", filepath.Join(dir, "y.obj")},
		{in, "-lods", "1,0.5", "-lod-layout", "stacked", "-o", filepath.Join(dir, "y.glb")},
		{in, "-target-tris", "100", "-report-out", filepath.Join(dir, "r.jpg"), "-o", filepath.Join(dir, "x.glb")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"mesh"}, bad...)...); code != clicore.ExitUsage {
			t.Errorf("mesh %v: exit %d, want ExitUsage", bad, code)
		}
	}
}

// TestResolveLODTargets mixes ratios and counts, which must still decrease once the base count turns counts into ratios.
func TestResolveLODTargets(t *testing.T) {
	levels, err := climesh.ParseLODTargets("1, 30000,0.01")
	if err != nil {
		t.Fatal(err)
	}
	got, err := climesh.ResolveLODTargets(levels, 500000)
	if err != nil || len(got) != 3 || got[0] != 1 || math.Abs(got[1]-0.06) > 1e-12 || got[2] != 0.01 {
		t.Errorf("resolve = %v, %v", got, err)
	}
	if _, err := climesh.ResolveLODTargets(levels, 20000); err == nil {
		t.Error("a count above the base after ratio 1 was accepted")
	}
	if _, err := climesh.ParseLODTargets("30000,30000"); err == nil {
		t.Error("repeated counts were accepted")
	}
}

// TestMeshProtectLandmarkPresets holds the landmark presets to the hands and face of a humanoid, and to refusing a model with no humanoid.
func TestMeshProtectLandmarkPresets(t *testing.T) {
	human := filepath.Join("..", "character", "autorig", "testdata", "human.obj")
	dir := t.TempDir()
	doc := runMeshJSON(t, human, "-protect", "character:4", "-target-tris", "800", "-o", filepath.Join(dir, "human.glb"))
	byName := map[string]scenemesh.ProtectRegion{}
	for _, r := range doc.Protected {
		byName[r.Name] = r
	}
	for _, name := range []string{"head", "face", "hand.L", "hand.R"} {
		if _, ok := byName[name]; !ok {
			t.Fatalf("protected %v, want %s", doc.Protected, name)
		}
	}
	// human.sculpt.yaml puts the hands at x = ±0.79, y = 1.44 and the head at y = 1.66.
	for name, x := range map[string]float32{"hand.L": 0.79, "hand.R": -0.79} {
		r := byName[name]
		if math.Abs(float64(r.Center.X-x)) > 0.1 || math.Abs(float64(r.Center.Y-1.44)) > 0.08 || r.Weight != 4 {
			t.Errorf("%s at %v radius %g weight %g, want near (%g, 1.44) weight 4", name, r.Center, r.Radius, r.Weight, x)
		}
	}
	if f := byName["face"]; math.Abs(float64(f.Center.Y-1.66)) > 0.1 || f.Center.Z <= 0 {
		t.Errorf("face at %v, want in front of the head at y 1.66", f.Center)
	}

	// The same humanoid turned half round to face -Z: the face moves behind the head's centre, and its own left hand to -X.
	src, err := os.ReadFile(human)
	if err != nil {
		t.Fatal(err)
	}
	var turned strings.Builder
	for line := range strings.Lines(string(src)) {
		var x, y, z float64
		if n, _ := fmt.Sscanf(line, "v %g %g %g", &x, &y, &z); n == 3 && strings.HasPrefix(line, "v ") {
			fmt.Fprintf(&turned, "v %g %g %g\n", -x, y, -z)
			continue
		}
		turned.WriteString(line)
	}
	back := filepath.Join(dir, "back.obj")
	clitest2.WriteFile(t, back, turned.String())
	bdoc := runMeshJSON(t, back, "-protect", "character:4", "-target-tris", "800", "-o", filepath.Join(dir, "back.glb"))
	bByName := map[string]scenemesh.ProtectRegion{}
	for _, r := range bdoc.Protected {
		bByName[r.Name] = r
	}
	for name, x := range map[string]float32{"hand.L": -0.79, "hand.R": 0.79} {
		r, ok := bByName[name]
		if !ok || math.Abs(float64(r.Center.X-x)) > 0.1 || math.Abs(float64(r.Center.Y-1.44)) > 0.08 {
			t.Errorf("facing -Z: %s at %v (found %v), want near (%g, 1.44)", name, r.Center, ok, x)
		}
	}
	if f, ff := bByName["face"], byName["face"]; math.Abs(float64(f.Center.Y-ff.Center.Y)) > 0.03 || math.Abs(float64(f.Center.Z+ff.Center.Z)) > 0.03 {
		t.Errorf("facing -Z: face at %v, want the +Z face's %v turned half round", f.Center, ff.Center)
	}

	ballDir := t.TempDir()
	var b strings.Builder
	objSphere(&b, 0, [3]float64{0, 1, 0}, 1, 12, 16, false, 0, 0)
	ball := filepath.Join(ballDir, "ball.obj")
	clitest2.WriteFile(t, ball, b.String())
	code, stdout, _ := clitest1.RunCapture(t, "mesh", ball, "-protect", "hands", "-target-tris", "100", "-o", filepath.Join(ballDir, "b.glb"), "-json")
	if code == clicore.ExitOK || !strings.Contains(stdout, "-protect hands") {
		t.Errorf("-protect hands on a ball: exit %d, stdout %s", code, stdout)
	}
}

// TestMeshCleanupKeepsTwoSidedSheet holds -cleanup duplicates to keeping a quad's back faces, its triangles repeated in the other winding, which is how a hair card or cape is made two-sided without a double-sided material.
func TestMeshCleanupKeepsTwoSidedSheet(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sheet.obj")
	clitest2.WriteFile(t, in, "v 0 0 0\nv 1 0 0\nv 1 1 0\nv 0 1 0\nf 1 2 3\nf 1 3 4\nf 1 3 2\nf 1 4 3\nf 2 3 1\n")
	doc := runMeshJSON(t, in, "-cleanup", "duplicates", "-o", filepath.Join(dir, "clean.glb"))
	if doc.Cleanup == nil || doc.Cleanup.DuplicateTriangles != 1 || doc.AfterTriangles != 4 {
		t.Errorf("cleanup %+v, %d triangles left; want the one repeat dropped and both sides' 4 triangles kept", doc.Cleanup, doc.AfterTriangles)
	}
}

// TestMeshFreeSeamsCarriesSkin holds -free-seams on a rigged humanoid to giving every vertex of the result the joint influences of the vertex it copies. Free-seam decimation drops the UVs before decimating, so it must reach the very mesh plain decimation reaches on the same rig without UVs, each vertex with the same influences.
func TestMeshFreeSeamsCarriesSkin(t *testing.T) {
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join("..", "character", "autorig", "testdata", "human.obj"))
	if err != nil {
		t.Fatal(err)
	}
	// A smooth normal per vertex, so the vertices weld for decimation, and in one copy a planar UV for -free-seams to map back to.
	var pos [][3]float64
	var faces [][3]int
	for line := range strings.Lines(string(src)) {
		var x, y, z float64
		var i, j, k int
		if n, _ := fmt.Sscanf(line, "v %g %g %g", &x, &y, &z); n == 3 && strings.HasPrefix(line, "v ") {
			pos = append(pos, [3]float64{x, y, z})
		} else if n, _ := fmt.Sscanf(line, "f %d %d %d", &i, &j, &k); n == 3 {
			faces = append(faces, [3]int{i, j, k})
		}
	}
	nrm := make([][3]float64, len(pos))
	for _, f := range faces {
		a, b, c := pos[f[0]-1], pos[f[1]-1], pos[f[2]-1]
		u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		n := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
		for _, i := range f {
			for a := range 3 {
				nrm[i-1][a] += n[a]
			}
		}
	}
	write := func(name string, uv bool) string {
		var b strings.Builder
		for i, p := range pos {
			n := nrm[i]
			l := math.Max(math.Sqrt(n[0]*n[0]+n[1]*n[1]+n[2]*n[2]), 1e-12)
			fmt.Fprintf(&b, "v %g %g %g\nvn %g %g %g\n", p[0], p[1], p[2], n[0]/l, n[1]/l, n[2]/l)
			if uv {
				fmt.Fprintf(&b, "vt %g %g\n", 0.25+0.2*p[0], p[1]/2)
			}
		}
		for _, f := range faces {
			if uv {
				fmt.Fprintf(&b, "f %d/%d/%d %d/%d/%d %d/%d/%d\n", f[0], f[0], f[0], f[1], f[1], f[1], f[2], f[2], f[2])
			} else {
				fmt.Fprintf(&b, "f %d//%d %d//%d %d//%d\n", f[0], f[0], f[1], f[1], f[2], f[2])
			}
		}
		path := filepath.Join(dir, name)
		clitest2.WriteFile(t, path, b.String())
		return path
	}
	riggedUV, _ := clitest4.RigModel(t, dir, write("uv.obj", true))
	riggedPlain, _ := clitest4.RigModel(t, dir, write("plain.obj", false))
	free := runMeshJSON(t, riggedUV, "-free-seams", "-target-tris", "800", "-o", filepath.Join(dir, "free.glb"))
	plain := runMeshJSON(t, riggedPlain, "-target-tris", "800", "-o", filepath.Join(dir, "plain.glb"))
	if free.AfterTriangles > 900 || free.AfterTriangles != plain.AfterTriangles {
		t.Fatalf("-free-seams kept %d triangles, plain decimation of the rig without UVs %d; want the same, about 800", free.AfterTriangles, plain.AfterTriangles)
	}
	type influence struct {
		joints  [4]uint16
		weights math3d.Vec4
	}
	influences := func(path string, wantUVs bool) map[math3d.Vec3]influence {
		sc := clitest2.LoadRestScene(t, path)
		out := map[math3d.Vec3]influence{}
		for _, d := range sc.Built.Drawables {
			for _, p := range d.Parts {
				m := p.Mesh
				if p.Skin == nil || len(p.Skin.Joints) != len(m.Positions) || len(p.Skin.Weights) != len(m.Positions) {
					t.Fatalf("%s: skin %v for %d vertices", path, p.Skin != nil, len(m.Positions))
				}
				if wantUVs && len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s: %d UVs for %d vertices", path, len(m.UVs), len(m.Positions))
				}
				for v, pv := range m.Positions {
					in := influence{p.Skin.Joints[v], p.Skin.Weights[v]}
					if o, ok := out[pv]; ok && o != in {
						t.Errorf("%s: two vertices at %v carry different influences %v and %v", path, pv, o, in)
					}
					out[pv] = in
				}
			}
		}
		return out
	}
	got, want := influences(filepath.Join(dir, "free.glb"), true), influences(filepath.Join(dir, "plain.glb"), false)
	if len(got) != len(want) {
		t.Fatalf("%d vertex positions, plain decimation %d", len(got), len(want))
	}
	for p, w := range want {
		if g, ok := got[p]; !ok || g != w {
			t.Errorf("vertex at %v carries %v, plain decimation %v", p, g, w)
		}
	}
}

// TestLODAutoFreeSeamsPerPart holds a .glb -lods chain to decimating across the UV seams only the parts the seams hold past their share: one part of eight spheres, each its own chart full of cuts, which plain decimation stops well above, and one smooth sphere in one chart, which reaches it with its seams kept and so keeps its texture coordinates. Parts decimated as one surface (-toon's joinParts) never reach free seams, so they are not retried or marked.
func TestLODAutoFreeSeamsPerPart(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("mtllib parts.mtl\no model\nusemtl charts\n")
	base := 0
	for k := range 8 {
		base += objCutSphere(&b, base, [3]float64{float64(k) * 2.5, 1, 0}, 1, 12, 16, float64(k)/8+0.01, float64(k+1)/8-0.01)
	}
	b.WriteString("usemtl smooth\n")
	objSphere(&b, base, [3]float64{0, 4, 0}, 1, 24, 32, true, 0, 1)
	clitest2.WriteFile(t, filepath.Join(dir, "parts.mtl"), "newmtl charts\nKd 0.8 0.2 0.2\nmap_Kd parts.png\nnewmtl smooth\nKd 0.2 0.2 0.8\nmap_Kd parts.png\n")
	clitest2.WriteFile(t, filepath.Join(dir, "parts.png"), string(clitest1.GenPNG(t, color.RGBA{R: 255, G: 255, B: 255, A: 255})))
	in := filepath.Join(dir, "parts.obj")
	clitest2.WriteFile(t, in, b.String())

	load := func() *sceneclothedit1.Scene {
		t.Helper()
		sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("w", "w", "parts.obj"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %v", err, ds)
		}
		return sc
	}
	counts := func(sc *sceneclothedit1.Scene) (tris, verts int, parts []int) {
		for d := range scenelod.CaptureLODParts(sc.Built) {
			for _, p := range d.Parts {
				tris += climesh.PartTriangles(p)
				verts += len(p.Mesh.Positions)
				parts = append(parts, climesh.PartTriangles(p))
			}
		}
		return tris, verts, parts
	}
	// run decimates lod1 and returns the levels and lod1's parts, the charted part first.
	run := func(free, auto, joinParts bool) ([]clicore.LodLevelResult, []scenemodel.Part) {
		t.Helper()
		sc := load()
		tris, verts, baseParts := counts(sc)
		if len(baseParts) != 2 {
			t.Fatalf("the model has %d parts, want 2", len(baseParts))
		}
		coarse, stats, restore, err := climesh.DecimateLODLevels(sc.Built, []float64{1, 0.04}, 0, 0, free, auto, nil, joinParts, false, tris, verts, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer restore()
		for _, ps := range coarse[0] {
			if len(ps) != 2 {
				t.Fatalf("lod1 has %d parts, want 2", len(ps))
			}
			if climesh.PartTriangles(ps[0]) < climesh.PartTriangles(ps[1]) {
				ps[0], ps[1] = ps[1], ps[0]
			}
			return stats, ps
		}
		t.Fatal("lod1 has no drawable")
		return nil, nil
	}
	held, heldParts := run(false, false, false)
	allFree, allFreeParts := run(true, false, false)
	freed, freedParts := run(false, true, false)
	t.Logf("lod1 parts %d/%d with the seams kept, %d/%d auto, %d/%d all free", climesh.PartTriangles(heldParts[0]), climesh.PartTriangles(heldParts[1]), climesh.PartTriangles(freedParts[0]), climesh.PartTriangles(freedParts[1]), climesh.PartTriangles(allFreeParts[0]), climesh.PartTriangles(allFreeParts[1]))
	if held[1].FreeSeams || !freed[1].FreeSeams || !allFree[1].FreeSeams {
		t.Fatalf("freeSeams %v kept, %v auto, %v -free-seams; want the seams kept unmarked", held[1].FreeSeams, freed[1].FreeSeams, allFree[1].FreeSeams)
	}
	if freed[1].Triangles >= held[1].Triangles || climesh.PartTriangles(freedParts[0]) != climesh.PartTriangles(allFreeParts[0]) {
		t.Errorf("auto free seams kept %d triangles, the seams %d; charted part %d, -free-seams %d", freed[1].Triangles, held[1].Triangles, climesh.PartTriangles(freedParts[0]), climesh.PartTriangles(allFreeParts[0]))
	}
	// The smooth sphere reached its share with its seams kept, so it keeps that mesh and its UVs, which -free-seams would have projected anew.
	if !slices.Equal(freedParts[1].Mesh.UVs, heldParts[1].Mesh.UVs) || slices.Equal(allFreeParts[1].Mesh.UVs, heldParts[1].Mesh.UVs) {
		t.Errorf("the smooth sphere's lod1 UVs: auto equal to kept %v, -free-seams equal to kept %v; want auto kept and -free-seams changed", slices.Equal(freedParts[1].Mesh.UVs, heldParts[1].Mesh.UVs), slices.Equal(allFreeParts[1].Mesh.UVs, heldParts[1].Mesh.UVs))
	}
	if got := climesh.PartTriangles(freedParts[0]) + climesh.PartTriangles(freedParts[1]); got != freed[1].Triangles {
		t.Errorf("lod1 counts %d triangles, its parts hold %d", freed[1].Triangles, got)
	}
	joinedHeld, _ := run(false, false, true)
	if joined, _ := run(false, true, true); joined[1].FreeSeams || joined[1].Triangles != joinedHeld[1].Triangles {
		t.Errorf("joinParts: lod1 freeSeams %v with %d triangles; want it unmarked, as joinParts with the seams kept leaves it (%d)", joined[1].FreeSeams, joined[1].Triangles, joinedHeld[1].Triangles)
	}
}

// TestMeshTargetTrisBudgetsTheWholeModel holds -target-tris to one budget for the whole model, as -lods counts and kiln character's game.tris read it: a model of three spheres, two of them parts of one object and the third an object of its own, comes out with about the budget in all, each part decimated by its share, rather than with the budget for each part.
func TestMeshTargetTrisBudgetsTheWholeModel(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("mtllib parts.mtl\no body\nusemtl red\n")
	base := objSphere(&b, 0, [3]float64{0, 1, 0}, 1, 24, 32, false, 0, 0)
	b.WriteString("usemtl blue\n")
	base += objSphere(&b, base, [3]float64{2.5, 1, 0}, 1, 24, 32, false, 0, 0)
	b.WriteString("o prop\nusemtl red\n")
	objSphere(&b, base, [3]float64{5, 1, 0}, 1, 24, 32, false, 0, 0)
	clitest2.WriteFile(t, filepath.Join(dir, "parts.mtl"), "newmtl red\nKd 0.8 0.2 0.2\nnewmtl blue\nKd 0.2 0.2 0.8\n")
	in := filepath.Join(dir, "parts.obj")
	clitest2.WriteFile(t, in, b.String())
	const budget = 1200
	doc := runMeshJSON(t, in, "-target-tris", strconv.Itoa(budget), "-o", filepath.Join(dir, "out.glb"))
	if doc.BeforeTriangles < 3*budget {
		t.Fatalf("the model has %d triangles, want over three budgets so each part alone stays over it", doc.BeforeTriangles)
	}
	if doc.AfterTriangles > budget || doc.AfterTriangles < budget*9/10 {
		t.Errorf("-target-tris %d kept %d of %d triangles, want about the budget for the whole model", budget, doc.AfterTriangles, doc.BeforeTriangles)
	}
}
