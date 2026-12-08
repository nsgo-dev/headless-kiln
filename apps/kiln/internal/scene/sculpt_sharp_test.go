package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

func TestSolveQEF(t *testing.T) {
	near := func(got, want [3]float64, tol float64) bool {
		for c := range 3 {
			if math.Abs(got[c]-want[c]) > tol {
				return false
			}
		}
		return true
	}
	// Two planes, x = 0 and y = 0, meet on the z axis: the fit is the point of that line nearest m.
	x, rank := solveQEF([][3]float64{{0, 0.4, 0.1}, {0.3, 0, 0.9}}, [][3]float64{{1, 0, 0}, {0, 1, 0}}, [3]float64{0.3, 0.2, 0.7}, nil)
	if rank != 2 || !near(x, [3]float64{0, 0, 0.7}, 1e-12) {
		t.Errorf("two planes: %v rank %d, want (0, 0, 0.7) rank 2", x, rank)
	}
	// Three axis planes meet at their corner exactly.
	x, rank = solveQEF([][3]float64{{0.1, 5, 5}, {5, 0.2, 5}, {5, 5, 0.3}}, [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, [3]float64{0.4, 0.4, 0.4}, nil)
	if rank != 3 || !near(x, [3]float64{0.1, 0.2, 0.3}, 1e-12) {
		t.Errorf("three planes: %v rank %d, want (0.1, 0.2, 0.3) rank 3", x, rank)
	}
	// One plane, z = 0.5, moves m straight onto it.
	x, rank = solveQEF([][3]float64{{0, 0, 0.5}, {1, 1, 0.5}}, [][3]float64{{0, 0, 1}, {0, 0, 1}}, [3]float64{0.1, 0.2, 0.9}, nil)
	if rank != 1 || !near(x, [3]float64{0.1, 0.2, 0.5}, 1e-12) {
		t.Errorf("one plane: %v rank %d, want (0.1, 0.2, 0.5) rank 1", x, rank)
	}
	// Three planes at random orientations through a random point meet there, which needs the Jacobi rotations to converge; the same input always gives the same bits.
	rng := rand.New(rand.NewPCG(3, 8))
	for range 200 {
		q := [3]float64{rng.Float64(), rng.Float64(), rng.Float64()}
		var ps, ns [][3]float64
		for range 3 + rng.IntN(4) {
			n := unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
			// A point on the plane through q with normal n.
			d := unit3([3]float64{n[1], -n[0] + 0.3, n[2] + 0.1})
			s := rng.Float64()
			ps = append(ps, [3]float64{q[0] + s*(d[0]-n[0]*dot3(d, n)), q[1] + s*(d[1]-n[1]*dot3(d, n)), q[2] + s*(d[2]-n[2]*dot3(d, n))})
			ns = append(ns, n)
		}
		m := [3]float64{0.5, 0.5, 0.5}
		x, rank := solveQEF(ps, ns, m, nil)
		if rank == 3 && !near(x, q, 1e-9) {
			t.Fatalf("random planes through %v: fit %v", q, x)
		}
		if x2, r2 := solveQEF(ps, ns, m, nil); x2 != x || r2 != rank {
			t.Fatal("the same planes gave different fits")
		}
	}
}

// sharpCubeField is a unit box at resolution 32, sharp or not, with k 0.
func sharpCubeField(t *testing.T, sharp bool) *SculptField {
	t.Helper()
	return boxField(t, sharp, [3]float64{})
}

// boxField is a unit box turned by rot at resolution 32, sharp or not, with k 0.
func boxField(t *testing.T, sharp bool, rot [3]float64) *SculptField {
	t.Helper()
	doc := SculptDoc{Version: SculptVersion, Resolution: 32, Primitives: []SculptPrimitive{
		{Shape: "box", Size: [3]float64{1, 1, 1}, Rot: rot, K: new(0.0), Sharp: sharp},
	}}
	f, err := CompileSculpt(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// cubeCorners are the corners of the unit box about the origin.
func cubeCorners() [][3]float64 {
	var out [][3]float64
	for _, x := range []float64{-0.5, 0.5} {
		for _, y := range []float64{-0.5, 0.5} {
			for _, z := range []float64{-0.5, 0.5} {
				out = append(out, [3]float64{x, y, z})
			}
		}
	}
	return out
}

// worstCornerError is the largest, over the unit box's corners, of the distance from the corner to the nearest vertex of m.
func worstCornerError(m render3d.Mesh) float64 {
	worst := 0.0
	for _, c := range cubeCorners() {
		best := math.Inf(1)
		for _, p := range m.Positions {
			best = math.Min(best, math.Sqrt(sq(float64(p.X)-c[0])+sq(float64(p.Y)-c[1])+sq(float64(p.Z)-c[2])))
		}
		worst = math.Max(worst, best)
	}
	return worst
}

// weldByPosition is m's indices with every vertex replaced by the first vertex at the same position.
func weldByPosition(m render3d.Mesh) []uint32 {
	first := map[math3d.Vec3]uint32{}
	out := make([]uint32, len(m.Indices))
	for i, v := range m.Indices {
		w, ok := first[m.Positions[v]]
		if !ok {
			w = v
			first[m.Positions[v]] = v
		}
		out[i] = w
	}
	return out
}

// onCubeEdges is how many of p's coordinates lie within tol of ±0.5: 2 on an edge of the unit box, 3 at a corner.
func onCubeEdges(p math3d.Vec3, tol float64) int {
	n := 0
	for _, v := range [3]float32{p.X, p.Y, p.Z} {
		if math.Abs(math.Abs(float64(v))-0.5) <= tol {
			n++
		}
	}
	return n
}

// normalsAt groups m's distinct normals by exact position.
func normalsAt(m render3d.Mesh) map[math3d.Vec3][]math3d.Vec3 {
	out := map[math3d.Vec3][]math3d.Vec3{}
	for i, p := range m.Positions {
		n := m.Normals[i]
		dup := false
		for _, o := range out[p] {
			if o.Sub(n).LenSq() < 1e-8 {
				dup = true
			}
		}
		if !dup {
			out[p] = append(out[p], n)
		}
	}
	return out
}

func TestSculptSharpCube(t *testing.T) {
	f := sharpCubeField(t, true)
	v := f.Voxel()
	m, _, ext, err := f.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if ext.FeatureVertices == 0 || len(ext.SharpFeatures) != 1 || ext.SharpFeatures[0] != ext.FeatureVertices {
		t.Fatalf("extraction %+v, want feature vertices all held by the box", ext)
	}
	if e := worstCornerError(m); e > 0.05*v {
		t.Errorf("a corner is %.3f voxels from its nearest vertex, want within 0.05", e/v)
	}
	// Every vertex on an edge lies on the surface, and carries a normal per face it touches; every other vertex's normal is its face's axis.
	byPos := normalsAt(m)
	edges := 0
	for i, p := range m.Positions {
		on := onCubeEdges(p, 0.05*v)
		if on >= 2 {
			edges++
			if d := f.SDF(float64(p.X), float64(p.Y), float64(p.Z)); math.Abs(d) > 0.02*v {
				t.Errorf("edge vertex %v is %.3f voxels off the surface", p, d/v)
			}
			if got := len(byPos[p]); got < on {
				t.Errorf("vertex %v on %d faces carries %d normals", p, on, got)
			}
			continue
		}
		n := m.Normals[i]
		if a := max(math.Abs(float64(n.X)), math.Abs(float64(n.Y)), math.Abs(float64(n.Z))); a < math.Cos(2*math.Pi/180) {
			t.Errorf("face vertex %v has normal %v, more than 2 degrees off its axis", p, n)
		}
	}
	if edges < 12*20 {
		t.Errorf("%d vertices on the edges, want the edges lined with them", edges)
	}
	// The split copies vertices along the creases, so the mesh is closed once welded by position, as AnalyzeTopology and the exporters weld it.
	if b, nm := countOpenEdges(weldByPosition(m)); b > 0 || nm > 0 {
		t.Errorf("%d boundary and %d non-manifold edges after the split, welded by position", b, nm)
	}

	// The same file gives the same bytes.
	again, _, _, err := sharpCubeField(t, true).PolygonizeStats()
	if err != nil || !reflect.DeepEqual(again, m) {
		t.Fatalf("a second extraction differs (%v)", err)
	}
}

// TestSculptSharpTurnedBox checks a box turned off the grid's axes, where Surface Nets cuts every edge: with sharp most of the vertices along its edges lie on them.
func TestSculptSharpTurnedBox(t *testing.T) {
	rot := [3]float64{0.3, 0.5, 0.2}
	onEdges := func(sharp bool) int {
		f := boxField(t, sharp, rot)
		m, _, err := f.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range m.Positions {
			x, y, z := f.prims[0].local(float64(p.X), float64(p.Y), float64(p.Z))
			if onCubeEdges(math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}, 0.05*f.Voxel()) >= 2 {
				n++
			}
		}
		return n
	}
	// The edges are 12 m long, about 280 voxels at this resolution.
	sharp, plain := onEdges(true), onEdges(false)
	if sharp < 150 || sharp < 5*plain {
		t.Errorf("%d vertices within 0.05 voxels of an edge with sharp, %d without, want most of the edge cells with it", sharp, plain)
	}
	t.Logf("vertices on the edges: sharp %d, plain %d", sharp, plain)
}

func TestSculptSharpSmoothDecimate(t *testing.T) {
	f := sharpCubeField(t, true)
	v := f.Voxel()
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	run := func(opts MeshProcessOptions) render3d.Mesh {
		t.Helper()
		sc := WrapSculptAsScene("cube", []scenemodel.Part{{Mesh: cloneMesh(m), Material: f.BaseMaterial()}})
		if _, err := ApplyMeshModifiers(sc.Built, opts); err != nil {
			t.Fatal(err)
		}
		for name, info := range AnalyzeTopology(sc) {
			if !info.Watertight || info.InvertedWinding {
				t.Fatalf("%s: %+v, want watertight and outward", name, info)
			}
		}
		return sc.Built.Drawables[0].Parts[0].Mesh
	}
	smooth := OrganicDeformOptions{SmoothIterations: 2, KeepCreases: true}
	sm := run(MeshProcessOptions{Organic: smooth})
	if e := worstCornerError(sm); e > 0.1*v {
		t.Errorf("after smoothing a corner is %.3f voxels from its nearest vertex", e/v)
	}
	// Without KeepCreases the corners round off, as kiln mesh -smooth still does.
	if e := worstCornerError(run(MeshProcessOptions{Organic: OrganicDeformOptions{SmoothIterations: 2}})); e < 0.1*v {
		t.Errorf("smoothing without KeepCreases kept the corners (%.3f voxels), so the test proves nothing", e/v)
	}
	dec := run(MeshProcessOptions{Organic: smooth, TargetTriangles: 500, UnwrapUV: true})
	if tris := len(dec.Indices) / 3; tris > 600 {
		t.Errorf("decimated to %d triangles, want about 500", tris)
	}
	split := 0
	for _, ns := range normalsAt(dec) {
		if len(ns) >= 2 {
			split++
		}
	}
	if split < 8 {
		t.Errorf("%d positions carry split normals after decimation, want the creases kept", split)
	}
}

// TestSculptSharpHardCut cuts a sharp k 0 hole through a sphere: the rims come out as feature vertices, and no triangle folds over, facing against the field's gradient at its centroid, at any of the resolutions tried. Plain Surface Nets folds a few triangles on the same cut, which proves the check sees folds.
func TestSculptSharpHardCut(t *testing.T) {
	mk := func(res int, sharp bool) *SculptField {
		doc := SculptDoc{Version: SculptVersion, Resolution: res, Smoothness: 0.05, Primitives: []SculptPrimitive{
			{Shape: "sphere", Radius: 0.5},
			{Shape: "capsule", Op: "subtract", A: [3]float64{0.05, -1, 0.03}, B: [3]float64{0.05, 1, 0.03}, Radius: 0.17, K: new(0.0), Sharp: sharp},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	// folds counts the triangles whose normal faces against the field's gradient at their centroid, by central differences 0.005 voxels wide.
	folds := func(f *SculptField, m render3d.Mesh) int {
		e := 0.005 * f.Voxel()
		n := 0
		for tri := 0; tri+2 < len(m.Indices); tri += 3 {
			a, b, c := m.Positions[m.Indices[tri]], m.Positions[m.Indices[tri+1]], m.Positions[m.Indices[tri+2]]
			fn := vec64(b.Sub(a).Cross(c.Sub(a)))
			x, y, z := float64(a.X+b.X+c.X)/3, float64(a.Y+b.Y+c.Y)/3, float64(a.Z+b.Z+c.Z)/3
			g := [3]float64{f.SDF(x+e, y, z) - f.SDF(x-e, y, z), f.SDF(x, y+e, z) - f.SDF(x, y-e, z), f.SDF(x, y, z+e) - f.SDF(x, y, z-e)}
			if dot3(fn, g) < 0 {
				n++
			}
		}
		return n
	}
	plainFolds := 0
	for _, res := range []int{24, 32, 40, 48, 64, 80} {
		f := mk(res, true)
		m, _, ext, err := f.PolygonizeStats()
		if err != nil {
			t.Fatal(err)
		}
		if ext.FeatureVertices < res {
			t.Errorf("resolution %d: %d feature vertices, want the rims of the hole", res, ext.FeatureVertices)
		}
		if n := folds(f, m); n > 0 {
			t.Errorf("resolution %d: %d triangles fold over on the sharp cut", res, n)
		}
		pf := mk(res, false)
		plain, _, err := pf.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		plainFolds += folds(pf, plain)
	}
	if plainFolds == 0 {
		t.Error("plain Surface Nets folds no triangle either, so the check proves nothing")
	}
}

// TestSculptSharpRoundStaysOnSurface checks a sharp box whose round is a quarter of a voxel, where the planes of its faces meet outside the round: its feature vertices settle onto the round instead of standing proud of it at the sharp corner, so no vertex lies further off the surface, or more than 0.1 voxel off it more often, than plain Surface Nets' do (a box square to the grid has none beyond 0.1; a turned one has a few plain vertices that the cell's walls keep off the round).
func TestSculptSharpRoundStaysOnSurface(t *testing.T) {
	for _, rot := range [][3]float64{{}, {0.3, 0.5, 0.2}} {
		offSurface := func(sharp bool) (worst float64, over, features int) {
			doc := SculptDoc{Version: SculptVersion, Resolution: 32, Primitives: []SculptPrimitive{
				{Shape: "box", Size: [3]float64{1, 0.6, 0.8}, Round: 0.25 / 29, Rot: rot, Sharp: sharp},
			}}
			f, err := CompileSculpt(&doc, 0)
			if err != nil {
				t.Fatal(err)
			}
			if r := f.prims[0].round / f.Voxel(); r < 0.15 || r > 0.35 {
				t.Fatalf("round is %.2f voxels, want about a quarter", r)
			}
			m, _, ext, err := f.PolygonizeStats()
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range m.Positions {
				d := math.Abs(f.SDF(float64(p.X), float64(p.Y), float64(p.Z))) / f.Voxel()
				worst = math.Max(worst, d)
				if d > 0.1 {
					over++
				}
			}
			return worst, over, ext.FeatureVertices
		}
		sw, so, feats := offSurface(true)
		pw, po, _ := offSurface(false)
		if feats == 0 {
			t.Errorf("rot %v: no feature vertex, want the bevelled edges creased", rot)
		}
		if sw > max(0.1, pw) || so > po {
			t.Errorf("rot %v: sharp vertices lie up to %.3f voxels off the rounded surface, %d beyond 0.1; plain up to %.3f, %d beyond", rot, sw, so, pw, po)
		}
		if rot == [3]float64{} && sw > 0.1 {
			t.Errorf("a vertex of the square box lies %.3f voxels off the rounded surface, want within 0.1", sw)
		}
	}
}

// TestSculptSharpKeepsK checks that sharp does not change k: without k a sharp primitive joins over the document's smoothness and with k over its own, as the same primitive without sharp does, and a k above 0 compiles.
func TestSculptSharpKeepsK(t *testing.T) {
	mk := func(sharp bool, k *float64) *SculptField {
		doc := SculptDoc{Version: SculptVersion, Resolution: 32, Smoothness: 0.1, Primitives: []SculptPrimitive{
			{Shape: "box", Size: [3]float64{1, 0.4, 0.6}},
			{Shape: "box", Pos: [3]float64{0.3, 0.3, 0}, Size: [3]float64{0.3, 0.4, 0.3}, Sharp: sharp, K: k},
		}}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	for _, k := range []*float64{nil, new(0.05), new(0.0)} {
		fs, fp := mk(true, k), mk(false, k)
		if fs.prims[1].k != fp.prims[1].k || fs.prims[1].cb != fp.prims[1].cb {
			t.Errorf("k %v: sharp k %v band %v, plain k %v band %v", k, fs.prims[1].k, fs.prims[1].cb, fp.prims[1].k, fp.prims[1].cb)
		}
		for _, p := range [][3]float64{{0.15, 0.2, 0}, {0.3, 0.2, 0.15}, {0.45, 0.2, -0.1}} {
			if a, b := fs.SDF(p[0], p[1], p[2]), fp.SDF(p[0], p[1], p[2]); a != b {
				t.Errorf("k %v: SDF at %v: sharp %v, plain %v", k, p, a, b)
			}
		}
	}
	if k := mk(true, nil).prims[1].k; k != 0.1 {
		t.Errorf("a sharp primitive without k joins over %v, want the document's smoothness 0.1", k)
	}
}

func TestSculptSharpValidation(t *testing.T) {
	src := `version: 1
resolution: 24
primitives:
  - shape: sphere
    radius: 0.5
  - shape: sphere
    op: paint
    pos: [0.4, 0, 0]
    radius: 0.2
    color: "#ff0000"
    sharp: true
`
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	_, err := CompileSculpt(doc, 0)
	fe, ok := err.(*SculptFieldError)
	if !ok || fe.Field != "primitives[1].sharp" || fe.Msg != "sharp has no effect on a paint primitive, which never moves the surface" {
		t.Fatalf("sharp on paint: %v", err)
	}
	if d := SculptDiagnostic("t.sculpt.yaml", []byte(src), err); d.Line != 11 {
		t.Errorf("the error is on line %d, want 11", d.Line)
	}

	// sharp must be a bool.
	if _, ds := ParseSculpt("t.sculpt.yaml", []byte("version: 1\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: yes please\n")); len(ds) == 0 || ds[0].Code != diag.CodeSchema || ds[0].Line != 5 {
		t.Fatalf("sharp: yes please gave %v, want a schema error on line 5", ds)
	}
}

func TestSculptSharpUnused(t *testing.T) {
	check := func(name, src string, want int, wantLine int, wantText string) {
		t.Helper()
		doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, _, ext, err := f.PolygonizeStats()
		if err != nil {
			t.Fatal(err)
		}
		got := SculptSharpDiagnostics("t.sculpt.yaml", []byte(src), f, ext)
		if len(got) != want {
			t.Fatalf("%s: %d diagnostics %v, want %d", name, len(got), got, want)
		}
		if want == 0 {
			return
		}
		d := got[0]
		if d.Code != diag.CodeSculptSharpUnused || d.Severity != diag.Info || d.Line != wantLine || !strings.Contains(d.Message, wantText) {
			t.Errorf("%s: %+v, want sculpt-sharp-unused on line %d mentioning %q", name, d, wantLine, wantText)
		}
	}
	// A sharp sphere that blends into another over k 0.05 rounds the crease it would make, while k 0 keeps it.
	twoSpheres := "version: 1\nresolution: 64\nprimitives:\n  - shape: sphere\n    radius: 0.5\n  - shape: sphere\n    pos: [0.5, 0, 0]\n    radius: 0.3\n    k: %s\n    sharp: true\n"
	check("sharp sphere with k", fmt.Sprintf(twoSpheres, "0.05"), 1, 10, "k 0.05 m")
	check("sharp sphere with k 0", fmt.Sprintf(twoSpheres, "0"), 0, 0, "")
	// A lone smooth sphere has no crease to keep.
	check("sphere", "version: 1\nresolution: 24\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: true\n", 1, 6, "no vertex near it")
	// A box whose round spans several voxels has rounded edges.
	check("round box", "version: 1\nresolution: 24\nprimitives:\n  - shape: box\n    size: [1, 1, 1]\n    round: 0.2\n    sharp: true\n", 1, 7, "round of 0.2 m")
	// A box with a thin bevel keeps its creases, and copies of a repeated sharp box report once when none creases and not at all when one does.
	check("bevelled box", "version: 1\nresolution: 24\nprimitives:\n  - shape: box\n    size: [1, 1, 1]\n    round: 0.01\n    sharp: true\n", 0, 0, "")
	check("repeated spheres", "version: 1\nresolution: 48\nprimitives:\n  - shape: sphere\n    radius: 0.5\n    sharp: true\n    repeat: {count: 2, offset: [1.2, 0, 0]}\n", 1, 6, "primitives[0]#0")
}

// sharpShellDoc is a sphere and a unit box at x = 1 in a separate group smoothed twice, with the box sharp when boxSharp is set and the sphere when sphereSharp is, both mirrored across x when mirror is set.
func sharpShellDoc(boxSharp, sphereSharp, mirror bool) string {
	m := ""
	if mirror {
		m = "mirror: x\n"
	}
	return fmt.Sprintf(`version: 1
resolution: 48
%sgroups:
  - {name: plate, surface: separate, resolution: 32, smooth: 2}
primitives:
  - {shape: sphere, pos: [-0.2, 0, 0], radius: 0.4, sharp: %t, mirror: false}
  - {shape: box, pos: [1, 0, 0], size: [1, 1, 1], k: 0, group: plate, sharp: %t}
`, m, sphereSharp, boxSharp)
}

// TestSculptSharpShell checks a sharp primitive in a separate group: only its own shell gates cells for it, on the shell's own grid, its feature vertices count toward the sculpt's extraction (twice for a reflected shell), and the group's smooth keeps its corners, while a sharp primitive of the main solid never gates the shell.
func TestSculptSharpShell(t *testing.T) {
	f := compileShellDoc(t, sharpShellDoc(true, false, false))
	shell := f.shells[0].field
	if f.HasSharp() || !shell.HasSharp() {
		t.Fatalf("HasSharp: main %v, shell %v, want only the shell's", f.HasSharp(), shell.HasSharp())
	}
	_, _, own, err := shell.extract(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	_, _, ext, err := f.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if ext.FeatureVertices == 0 || ext.FeatureVertices != own.FeatureVertices || len(ext.SharpFeatures) != 1 || ext.SharpFeatures[0] != ext.FeatureVertices {
		t.Fatalf("extraction %+v, shell's own %+v, want the shell's feature vertices, all held by the box", ext, own)
	}
	if ds := SculptSharpDiagnostics("t.sculpt.yaml", []byte(sharpShellDoc(true, false, false)), f, ext); len(ds) != 0 {
		t.Errorf("sculpt-sharp-unused on a box that creased its shell: %v", ds)
	}

	// The group's smooth keeps the box's corners where they are, and rounds them without sharp.
	worst := func(src string) float64 {
		t.Helper()
		f := compileShellDoc(t, src)
		sc, _, err := BuildSculptShellScene("plate", f, SculptSurfaceOptions{})
		if err != nil {
			t.Fatal(err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		shifted := render3d.Mesh{Positions: make([]math3d.Vec3, len(m.Positions))}
		for i, p := range m.Positions {
			shifted.Positions[i] = math3d.Vec3{X: p.X - 1, Y: p.Y, Z: p.Z}
		}
		return worstCornerError(shifted) / f.shells[0].field.Voxel()
	}
	if e := worst(sharpShellDoc(true, false, false)); e > 0.1 {
		t.Errorf("after the group's smooth a corner of the sharp box is %.3f shell voxels from its nearest vertex", e)
	}
	if e := worst(sharpShellDoc(false, false, false)); e < 0.1 {
		t.Errorf("the smooth box kept its corners (%.3f shell voxels), so the test proves nothing", e)
	}

	// A sharp sphere of the main solid gates only the main grid.
	g := compileShellDoc(t, sharpShellDoc(false, true, false))
	if !g.HasSharp() || g.shells[0].field.HasSharp() {
		t.Errorf("HasSharp: main %v, shell %v, want only the main solid's", g.HasSharp(), g.shells[0].field.HasSharp())
	}

	// A mirrored shell sampled on one side counts its feature vertices once per side.
	mf := compileShellDoc(t, sharpShellDoc(true, false, true))
	if mf.shells[0].mirror < 0 {
		t.Fatal("the mirrored box's shell is not reflected")
	}
	_, _, mown, err := mf.shells[0].field.extract(SculptMaxSampledTriangles)
	if err != nil {
		t.Fatal(err)
	}
	_, _, mext, err := mf.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if mown.FeatureVertices == 0 || mext.FeatureVertices != 2*mown.FeatureVertices {
		t.Errorf("mirrored extraction %d feature vertices, shell's own %d, want twice", mext.FeatureVertices, mown.FeatureVertices)
	}
}
