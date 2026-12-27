package scenetopology

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cubeFaces is a cube of side 1 at the origin with its own four vertices per face, wound outward.
func cubeFaces() []render3d.Mesh {
	quads := [][4]math3d.Vec3{
		{{Z: 1}, {X: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {Y: 1, Z: 1}},
		{{X: 1}, {}, {Y: 1}, {X: 1, Y: 1}},
		{{X: 1, Z: 1}, {X: 1}, {X: 1, Y: 1}, {X: 1, Y: 1, Z: 1}},
		{{}, {Z: 1}, {Y: 1, Z: 1}, {Y: 1}},
		{{Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1}, {Y: 1}},
		{{}, {X: 1}, {X: 1, Z: 1}, {Z: 1}},
	}
	var out []render3d.Mesh
	for _, q := range quads {
		out = append(out, render3d.Mesh{
			Positions: q[:], UVs: []math3d.Vec2{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		})
	}
	return out
}

// scene puts every mesh in an object of its own, moved by the vector beside it.
func scene(at math3d.Vec3, meshes ...render3d.Mesh) *scenemodel.Built {
	b := &scenemodel.Built{}
	for _, m := range meshes {
		n := scene3d.NewNode("part")
		n.SetPosition(at)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: "part", Parts: []scenemodel.Part{{Mesh: m}}})
	}
	return b
}

func TestAnalyzeModelWeldsAcrossParts(t *testing.T) {
	got := AnalyzeModel(scene(math3d.Vec3{X: 3}, cubeFaces()...))
	want := ModelTopology{Parts: 6, Vertices: 24, UniqueVertices: 8, Triangles: 12, Edges: 18, Shells: 1, EulerCharacteristic: 2, SurfaceArea: 6, Volume: 1, Watertight: true, Manifold: true, HasUVs: true}
	if *got != want {
		t.Errorf("a cube in six parts:\ngot  %+v\nwant %+v", *got, want)
	}
	if got := AnalyzeModel(scene(math3d.Vec3{}, cubeFaces()[1:]...)); got.Watertight || !got.Manifold || got.BoundaryEdges != 4 || got.EulerCharacteristic != 1 {
		t.Errorf("a cube without a face: %+v", *got)
	}
}

func TestAnalyzeModelDefects(t *testing.T) {
	flipped := cubeFaces()
	flipped[0].Indices = []uint32{0, 2, 1, 0, 3, 2}
	if got := AnalyzeModel(scene(math3d.Vec3{}, flipped...)); !got.Watertight || got.Manifold || got.InconsistentEdges != 4 {
		t.Errorf("a cube with a flipped face: %+v", *got)
	}
	twice := cubeFaces()
	twice[0].Indices = append(twice[0].Indices, 0, 1, 2, 0, 0, 1)
	if got := AnalyzeModel(scene(math3d.Vec3{}, twice...)); got.Watertight || got.Manifold || got.DuplicateTriangles != 1 || got.DegenerateTriangles != 1 || got.NonManifoldEdges != 3 {
		t.Errorf("a cube with a doubled and a degenerate triangle: %+v", *got)
	}
	bad := cubeFaces()
	bad[2].Positions[1].X = float32(math.NaN())
	bad[2].UVs[0].X = 1.5
	if got := AnalyzeModel(scene(math3d.Vec3{}, bad...)); got.NonFiniteVertices != 1 || got.DegenerateTriangles != 1 || got.Watertight || got.UVsOutsideUnit != 1 {
		t.Errorf("a cube with a vertex that is not a number: %+v", *got)
	}
	// A sliver from the corner to 1e-6 m beside it: its area is above the limit, but two of its corners are one vertex.
	narrow := cubeFaces()
	narrow[0].Positions = append(narrow[0].Positions, math3d.Vec3{X: 1e-6, Z: 1})
	narrow[0].Indices = append(narrow[0].Indices, 0, 4, 2)
	if got := AnalyzeModel(scene(math3d.Vec3{}, narrow...)); !got.Watertight || !got.Manifold || got.DegenerateTriangles != 1 || got.Edges != 18 {
		t.Errorf("a cube with a triangle two corners of which weld: %+v", *got)
	}
	// The middle of an edge on one side only, closed by a triangle without area whose corners are apart.
	filled := cubeFaces()
	filled[0].Positions = append(filled[0].Positions, math3d.Vec3{X: 0.5, Z: 1})
	filled[0].Indices = []uint32{0, 4, 3, 4, 1, 2, 4, 2, 3, 0, 1, 4}
	if got := AnalyzeModel(scene(math3d.Vec3{}, filled...)); !got.Watertight || !got.Manifold || got.DegenerateTriangles != 1 || got.EulerCharacteristic != 2 {
		t.Errorf("a cube with an edge split on one side: %+v", *got)
	}
	loose := cubeFaces()
	loose[0].Positions = append(loose[0].Positions, math3d.Vec3{X: float32(math.Inf(1))})
	if got := AnalyzeModel(scene(math3d.Vec3{}, loose...)); !got.Watertight || got.NonFiniteVertices != 1 || got.DegenerateTriangles != 0 {
		t.Errorf("a cube with a loose vertex that is not finite: %+v", *got)
	}
	fan := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}, {Y: -1}}, Indices: []uint32{0, 1, 2, 0, 1, 3, 0, 1, 4}}
	if got := AnalyzeModel(scene(math3d.Vec3{}, fan)); got.NonManifoldEdges != 1 || got.HasUVs {
		t.Errorf("three triangles on one edge: %+v", *got)
	}
}

// TestAnalyzeModelMirrored joins a half to its mirrored copy, whose node turns the winding the way glTF draws it.
func TestAnalyzeModelMirrored(t *testing.T) {
	half := cubeFaces()
	open := append(append([]render3d.Mesh{}, half[:3]...), half[4:]...)
	b := scene(math3d.Vec3{}, open...)
	for _, d := range scene(math3d.Vec3{}, open...).Drawables {
		d.Node.SetScale(math3d.Vec3{X: -1, Y: 1, Z: 1})
		b.Drawables = append(b.Drawables, d)
	}
	if got := AnalyzeModel(b); !got.Watertight || !got.Manifold || got.Volume != 2 {
		t.Errorf("two halves of a box: %+v", *got)
	}
}

// TestHasArea holds HasArea to what AnalyzeModel counts as degenerate.
func TestHasArea(t *testing.T) {
	nan := float32(math.NaN())
	for name, c := range map[string]struct {
		corners [3]math3d.Vec3
		want    bool
	}{
		"face":               {[3]math3d.Vec3{{}, {X: 1}, {Y: 1}}, true},
		"two corners in one": {[3]math3d.Vec3{{}, {X: 1}, {X: 1}}, false},
		"two that weld":      {[3]math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1e-6}}, false},
		"on a line":          {[3]math3d.Vec3{{}, {X: 1}, {X: 0.5}}, false},
		"small":              {[3]math3d.Vec3{{}, {X: 1e-4}, {Y: 1e-4}}, true},
		"not a number":       {[3]math3d.Vec3{{}, {X: 1}, {Y: nan}}, false},
	} {
		if got := HasArea(c.corners[0], c.corners[1], c.corners[2]); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
		m := AnalyzeModel(scene(math3d.Vec3{}, render3d.Mesh{Positions: c.corners[:], Indices: []uint32{0, 1, 2}}))
		if got := m.DegenerateTriangles == 0; got != c.want {
			t.Errorf("%s: AnalyzeModel counts %d degenerate triangles", name, m.DegenerateTriangles)
		}
	}
}
