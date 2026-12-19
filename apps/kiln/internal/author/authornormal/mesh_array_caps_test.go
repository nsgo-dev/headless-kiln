package authornormal

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func arrayTestBuilt(name string, mesh render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode(name)
	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{name: node}},
		Drawables: []*scenemodel.Drawable{{
			Object: name,
			Node:   node,
			Parts:  []scenemodel.Part{{Mesh: mesh, Material: scenemodel.Material{Name: "rail"}}},
		}},
	}
}

// makeArrayTestTube is a smooth open square tube from x=-0.5 to x=0.5 whose side quads share their corner vertices, so it only has boundary edges at its two open rings.
func makeArrayTestTube() *scenemodel.Built {
	ring := [4][2]float32{{-0.5, -0.5}, {0.5, -0.5}, {0.5, 0.5}, {-0.5, 0.5}}
	var pos, nrm []math3d.Vec3
	for _, x := range []float32{-0.5, 0.5} {
		for _, c := range ring {
			pos = append(pos, math3d.Vec3{X: x, Y: c[0], Z: c[1]})
			nrm = append(nrm, math3d.Vec3{Y: c[0], Z: c[1]}.Norm())
		}
	}
	var idx []uint32
	for k := range uint32(4) {
		a, b := k, (k+1)%4
		idx = append(idx, a, b, b+4, a, b+4, a+4)
	}
	return arrayTestBuilt("tube", render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx})
}

// makeArrayTestPlug is a square quad at x in the tube's cross-section, facing +X or -X, closing one open ring.
func makeArrayTestPlug(x float32, facePlusX bool) *scenemodel.Built {
	pos := []math3d.Vec3{{X: x, Y: -0.5, Z: -0.5}, {X: x, Y: 0.5, Z: -0.5}, {X: x, Y: 0.5, Z: 0.5}, {X: x, Y: -0.5, Z: 0.5}}
	n := math3d.Vec3{X: -1}
	idx := []uint32{0, 2, 1, 0, 3, 2}
	if facePlusX {
		n = math3d.Vec3{X: 1}
		idx = []uint32{0, 1, 2, 0, 2, 3}
	}
	return arrayTestBuilt("plug", render3d.Mesh{Positions: pos, Normals: []math3d.Vec3{n, n, n, n}, Indices: idx})
}

func TestBuildMeshArrayFitLength(t *testing.T) {
	cases := []struct {
		name   string
		opts   MeshArrayOptions
		copies int
		sizeX  float64
	}{
		// Unit box, relative step 1: the last copy's origin may sit exactly at 3 m.
		{"exact multiple", MeshArrayOptions{FitLength: 3, HasFitLength: true}, 4, 4},
		{"partial step", MeshArrayOptions{FitLength: 2.5, HasFitLength: true}, 3, 3},
		{"shorter than step", MeshArrayOptions{FitLength: 0.4, HasFitLength: true}, 1, 1},
		// Constant 0.25 m plus relative 0.25 of the 1 m box gives a 0.5 m step.
		{"constant plus relative", MeshArrayOptions{FitLength: 2, HasFitLength: true, Offset: [3]float64{0.25, 0, 0}, HasOffset: true, Relative: [3]float64{0.25, 0, 0}, HasRelative: true}, 5, 3},
		// The step length counts every axis: (0.6, 0.8, 0) is 1 m long.
		{"diagonal step", MeshArrayOptions{FitLength: 2, HasFitLength: true, Offset: [3]float64{0.6, 0.8, 0}, HasOffset: true}, 3, 2.2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, rep, err := BuildMeshArray(makeArrayTestBox("m", 0), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Copies != tc.copies {
				t.Fatalf("copies = %d, want %d", rep.Copies, tc.copies)
			}
			if got := rep.Bounds.Size[0]; math.Abs(got-tc.sizeX) > 1e-4 {
				t.Fatalf("size x = %v, want %v", got, tc.sizeX)
			}
		})
	}

	errCases := []struct {
		name string
		opts MeshArrayOptions
		want string
	}{
		{"radial", MeshArrayOptions{Mode: ArrayModeRadial, FitLength: 2, HasFitLength: true}, "linear mode"},
		{"zero", MeshArrayOptions{FitLength: 0, HasFitLength: true}, "> 0"},
		{"zero step", MeshArrayOptions{FitLength: 2, HasFitLength: true, Offset: [3]float64{}, HasOffset: true}, "non-zero step"},
		{"too many", MeshArrayOptions{FitLength: 1e6, HasFitLength: true, Offset: [3]float64{1e-3, 0, 0}, HasOffset: true}, "more than"},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := BuildMeshArray(makeArrayTestBox("m", 0), tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestBuildMeshArrayCapTransforms(t *testing.T) {
	opts := MeshArrayOptions{
		Count:         3,
		Offset:        [3]float64{2, 0, 0},
		HasOffset:     true,
		RotStep:       [3]float64{0, 90, 0},
		ScaleStep:     [3]float64{2, 2, 2},
		HasScaleStep:  true,
		SeparateNodes: true,
		StartCap:      makeArrayTestPlug(0, false),
		EndCap:        makeArrayTestPlug(0, true),
	}
	out, rep, err := BuildMeshArray(makeArrayTestBox("m", 0), opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Caps != 2 || rep.Copies != 3 || rep.Nodes != 5 {
		t.Fatalf("report = %+v, want 3 copies, 2 caps, 5 nodes", rep)
	}
	want := map[string]struct {
		pos   math3d.Vec3
		yaw   float64
		scale float32
	}{
		"copy_002":  {math3d.Vec3{X: 4}, 180, 4},
		"start_cap": {math3d.Vec3{X: -2}, -90, 0.5},
		"end_cap":   {math3d.Vec3{X: 6}, 270, 8},
	}
	for name, w := range want {
		node := out.Nodes3D.Objects[name]
		if node == nil {
			t.Fatalf("missing node %s", name)
		}
		tr := node.Local
		if tr.Pos.Sub(w.pos).Len() > 1e-6 {
			t.Errorf("%s pos = %v, want %v", name, tr.Pos, w.pos)
		}
		if math.Abs(float64(tr.Scale.X-w.scale)) > 1e-6 || tr.Scale.X != tr.Scale.Y || tr.Scale.Y != tr.Scale.Z {
			t.Errorf("%s scale = %v, want %v", name, tr.Scale, w.scale)
		}
		wantRot := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, float32(w.yaw*math.Pi/180))
		if math.Abs(float64(tr.Rot.Dot(wantRot))) < 1-1e-6 {
			t.Errorf("%s rot = %v, want yaw %v", name, tr.Rot, w.yaw)
		}
	}
}

// arrayBoundaryEdges counts undirected edges used by exactly one triangle.
func arrayBoundaryEdges(m render3d.Mesh) int {
	uses := map[[2]uint32]int{}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		for k := range 3 {
			a, b := m.Indices[i+k], m.Indices[i+(k+1)%3]
			if a > b {
				a, b = b, a
			}
			uses[[2]uint32{a, b}]++
		}
	}
	n := 0
	for _, c := range uses {
		if c == 1 {
			n++
		}
	}
	return n
}

func TestBuildMeshArrayCapsMergeWatertight(t *testing.T) {
	build := func(merge float64) (*scenemodel.Built, MeshArrayReport) {
		t.Helper()
		out, rep, err := BuildMeshArray(makeArrayTestTube(), MeshArrayOptions{
			Count:    3,
			MergeEps: merge,
			// The plugs sit at the cap's own x = +-0.5, which the one-step cap offsets put on the tube's open rings.
			StartCap: makeArrayTestPlug(0.5, false),
			EndCap:   makeArrayTestPlug(-0.5, true),
		})
		if err != nil {
			t.Fatal(err)
		}
		return out, rep
	}

	out, rep := build(1e-4)
	if len(out.Drawables) != 1 || len(out.Drawables[0].Parts) != 1 {
		t.Fatalf("caps with the tube's material should merge into one part, got %d drawables", len(out.Drawables))
	}
	mesh := out.Drawables[0].Parts[0].Mesh
	if got := arrayBoundaryEdges(mesh); got != 0 {
		t.Fatalf("merged capped tube has %d boundary edges, want 0", got)
	}
	// 3 tube segments of 8 vertices share 2 interior rings, and both plugs weld onto the end rings: 16 vertices remain.
	if rep.Vertices != 16 || rep.MergedVertices != 16 || rep.Triangles != 28 {
		t.Fatalf("report = %+v, want 16 vertices, 16 merged, 28 triangles", rep)
	}
	if rep.Bounds.Min[0] != -0.5 || rep.Bounds.Max[0] != 2.5 {
		t.Fatalf("bounds = %+v, want x from -0.5 to 2.5", rep.Bounds)
	}

	unmerged, _ := build(0)
	if got := arrayBoundaryEdges(unmerged.Drawables[0].Parts[0].Mesh); got == 0 {
		t.Fatal("unmerged capped tube should keep open seams")
	}
}

func TestBuildMeshArrayCapsOwnMaterialAndUVs(t *testing.T) {
	cap := makeArrayTestBox("cap", 7)
	out, rep, err := BuildMeshArray(makeArrayTestBox("body", 0), MeshArrayOptions{
		Count:    2,
		UVOffset: [2]float64{0.5, 0},
		EndCap:   cap,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Caps != 1 || out.Materials != 2 || len(out.Drawables[0].Parts) != 2 {
		t.Fatalf("a cap with its own material should get its own part, got %d materials, report %+v", out.Materials, rep)
	}
	capPart := out.Drawables[0].Parts[1]
	if capPart.Material.Name != "cap" {
		t.Fatalf("cap part material = %q, want cap", capPart.Material.Name)
	}
	srcUVs := cap.Drawables[0].Parts[0].Mesh.UVs
	for i, uv := range capPart.Mesh.UVs {
		if uv != srcUVs[i] {
			t.Fatalf("cap UV %d = %v, want unshifted %v", i, uv, srcUVs[i])
		}
	}
	if rep.Bounds.Max[0] != 2.5 {
		t.Fatalf("end cap after 2 copies should end at x = 2.5, got %+v", rep.Bounds)
	}

	if _, _, err := BuildMeshArray(makeArrayTestBox("body", 0), MeshArrayOptions{Mode: ArrayModeGrid, StartCap: cap}); err == nil || !strings.Contains(err.Error(), "linear mode") {
		t.Fatalf("grid caps err = %v, want linear mode error", err)
	}
}
