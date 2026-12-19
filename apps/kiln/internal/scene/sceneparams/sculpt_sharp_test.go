package sceneparams

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenefactory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sharpCubeField is a unit box at resolution 32, sharp or not, with k 0.
func sharpCubeField(t *testing.T, sharp bool) *sceneclothedit2.SculptField {
	t.Helper()
	return boxField(t, sharp, [3]float64{})
}

// boxField is a unit box turned by rot at resolution 32, sharp or not, with k 0.
func boxField(t *testing.T, sharp bool, rot [3]float64) *sceneclothedit2.SculptField {
	t.Helper()
	doc := scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 32, Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "box", Size: [3]float64{1, 1, 1}, Rot: rot, K: new(0.0), Sharp: sharp},
	}}
	f, err := sceneclothedit2.CompileSculpt(&doc, 0)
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
			best = math.Min(best, math.Sqrt(scenesculpt.Sq(float64(p.X)-c[0])+scenesculpt.Sq(float64(p.Y)-c[1])+scenesculpt.Sq(float64(p.Z)-c[2])))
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
	if b, nm := scenesculpt.CountOpenEdges(weldByPosition(m)); b > 0 || nm > 0 {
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
			x, y, z := f.Prims[0].Local(float64(p.X), float64(p.Y), float64(p.Z))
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
	run := func(opts scenemesh.MeshProcessOptions) render3d.Mesh {
		t.Helper()
		sc := sceneclothedit2.WrapSculptAsScene("cube", []scenemodel.Part{{Mesh: scenecore2.CloneMesh(m), Material: f.BaseMaterial()}})
		if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, opts); err != nil {
			t.Fatal(err)
		}
		for name, info := range sceneclothedit2.AnalyzeTopology(sc) {
			if !info.Watertight || info.InvertedWinding {
				t.Fatalf("%s: %+v, want watertight and outward", name, info)
			}
		}
		return sc.Built.Drawables[0].Parts[0].Mesh
	}
	smooth := scenemesh.OrganicDeformOptions{SmoothIterations: 2, KeepCreases: true}
	sm := run(scenemesh.MeshProcessOptions{Organic: smooth})
	if e := worstCornerError(sm); e > 0.1*v {
		t.Errorf("after smoothing a corner is %.3f voxels from its nearest vertex", e/v)
	}
	// Without KeepCreases the corners round off, as kiln mesh -smooth still does.
	if e := worstCornerError(run(scenemesh.MeshProcessOptions{Organic: scenemesh.OrganicDeformOptions{SmoothIterations: 2}})); e < 0.1*v {
		t.Errorf("smoothing without KeepCreases kept the corners (%.3f voxels), so the test proves nothing", e/v)
	}
	dec := run(scenemesh.MeshProcessOptions{Organic: smooth, TargetTriangles: 500, UnwrapUV: true})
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
	shell := f.Shells[0].Field
	if f.HasSharp() || !shell.HasSharp() {
		t.Fatalf("HasSharp: main %v, shell %v, want only the shell's", f.HasSharp(), shell.HasSharp())
	}
	_, _, own, err := shell.Extract(scenesculpt.SculptMaxSampledTriangles)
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
	if ds := scenefactory.SculptSharpDiagnostics("t.sculpt.yaml", []byte(sharpShellDoc(true, false, false)), f, ext); len(ds) != 0 {
		t.Errorf("sculpt-sharp-unused on a box that creased its shell: %v", ds)
	}

	// The group's smooth keeps the box's corners where they are, and rounds them without sharp.
	worst := func(src string) float64 {
		t.Helper()
		f := compileShellDoc(t, src)
		sc, _, err := scenefloristry.BuildSculptShellScene("plate", f, scenesculpt.SculptSurfaceOptions{})
		if err != nil {
			t.Fatal(err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		shifted := render3d.Mesh{Positions: make([]math3d.Vec3, len(m.Positions))}
		for i, p := range m.Positions {
			shifted.Positions[i] = math3d.Vec3{X: p.X - 1, Y: p.Y, Z: p.Z}
		}
		return worstCornerError(shifted) / f.Shells[0].Field.Voxel()
	}
	if e := worst(sharpShellDoc(true, false, false)); e > 0.1 {
		t.Errorf("after the group's smooth a corner of the sharp box is %.3f shell voxels from its nearest vertex", e)
	}
	if e := worst(sharpShellDoc(false, false, false)); e < 0.1 {
		t.Errorf("the smooth box kept its corners (%.3f shell voxels), so the test proves nothing", e)
	}

	// A sharp sphere of the main solid gates only the main grid.
	g := compileShellDoc(t, sharpShellDoc(false, true, false))
	if !g.HasSharp() || g.Shells[0].Field.HasSharp() {
		t.Errorf("HasSharp: main %v, shell %v, want only the main solid's", g.HasSharp(), g.Shells[0].Field.HasSharp())
	}

	// A mirrored shell sampled on one side counts its feature vertices once per side.
	mf := compileShellDoc(t, sharpShellDoc(true, false, true))
	if mf.Shells[0].Mirror < 0 {
		t.Fatal("the mirrored box's shell is not reflected")
	}
	_, _, mown, err := mf.Shells[0].Field.Extract(scenesculpt.SculptMaxSampledTriangles)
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
