package animrootmotion

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func pbakeMikkWant(t *testing.T, pos, norm []math3d.Vec3, uv []math3d.Vec2, idx []uint32) []math3d.Vec4 {
	t.Helper()
	m := render3d.Mesh{Positions: pos, Normals: norm, UVs: uv, Indices: idx}
	if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
		t.Fatal(err)
	}
	return m.Tangents
}

// TestPoseBakeTangentsMirroredUV recomputes tangents on two unit quads facing +Z, the left laid out as glTF reads an image (u along +X, v down -Y) and the right mirroring U on its own vertices: the left gets W = +1, the right W = -1, as MikkTSpace gives.
func TestPoseBakeTangentsMirroredUV(t *testing.T) {
	pos := []math3d.Vec3{{X: 0}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {X: 1}, {X: 2}, {X: 2, Y: 1}, {X: 1, Y: 1}}
	uv := []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}, {X: 1, Y: 0}}
	norm := make([]math3d.Vec3, len(pos))
	for i := range norm {
		norm[i] = math3d.Vec3{Z: 1}
	}
	idx := []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7}
	got := pbakeComputeTangents(pos, norm, uv, idx)
	want := pbakeMikkWant(t, pos, norm, uv, idx)
	for i := range pos {
		w := float32(1)
		if i >= 4 {
			w = -1
		}
		if got[i] != want[i] || got[i].W != w {
			t.Fatalf("vertex %d: tangent %+v, MikkTSpace gives %+v, want W %g", i, got[i], want[i], w)
		}
	}
	if pbakeComputeTangents(pos, norm, uv, []uint32{0, 1, 99}) != nil {
		t.Fatal("out-of-range index: want nil tangents")
	}
}

// TestPoseBakeSkinnedBarMikkTangents bakes the bent bar and checks the recomputed tangents in the output GLB are MikkTSpace's on the baked primitive.
func TestPoseBakeSkinnedBarMikkTangents(t *testing.T) {
	opts := DefaultPoseBakeOptions()
	opts.Time = 1
	out, _, err := BakePoseGLB(pbakeTestSkinnedBarGLB(t), opts)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Meshes[0].Primitives[0]
	want := pbakeMikkWant(t, p.Positions, p.Normals, p.TexCoords0, p.Indices)
	if len(p.Tangents) != len(want) {
		t.Fatalf("%d tangents, want %d", len(p.Tangents), len(want))
	}
	for i := range want {
		if p.Tangents[i] != want[i] {
			t.Fatalf("vertex %d: tangent %+v, MikkTSpace gives %+v", i, p.Tangents[i], want[i])
		}
	}
}
