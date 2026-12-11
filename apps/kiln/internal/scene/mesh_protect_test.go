package scene

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// TestImportanceWarpInverts holds the warp to being invertible, so a decimation run on warped positions loses nothing when they come back, and to stretching the protected sphere by its weight.
func TestImportanceWarpInverts(t *testing.T) {
	w := newImportanceWarp([]ProtectRegion{
		{Center: math3d.Vec3{Y: 1.5}, Radius: 0.2, Weight: 4},
		{Center: math3d.Vec3{X: 0.3, Y: 0.4}, Radius: 0.1, Weight: 2.5},
	})
	for _, p := range []math3d.Vec3{{}, {Y: 1.55}, {X: 0.31, Y: 0.41}, {X: -2, Y: 3, Z: 1}, {Y: 1.5}, {X: 0.1, Y: 1.45, Z: -0.05}} {
		back := w.inverse(w.forward(p))
		if back.Sub(p).Len() > 1e-5 {
			t.Errorf("inverse(forward(%v)) = %v", p, back)
		}
	}
	one := newImportanceWarp([]ProtectRegion{{Center: math3d.Vec3{Y: 1.5}, Radius: 0.2, Weight: 4}})
	a, b := math3d.Vec3{Y: 1.5}, math3d.Vec3{X: 0.05, Y: 1.5}
	if got := one.forward(b).Sub(one.forward(a)).Len(); got < 0.19 || got > 0.21 {
		t.Errorf("a 5 cm step inside the weight-4 sphere warps to %.3f m, want 0.2", got)
	}
}

// TestProtectedDecimationTangentsFollowOutput holds the tangents of a normal-mapped mesh decimated with a protected region to the ones its output positions give: the decimation runs on warped positions, whose tangential stretch would otherwise rotate them.
func TestProtectedDecimationTangentsFollowOutput(t *testing.T) {
	const rings, segs = 24, 48
	m := testSphere([3]float32{}, 1, rings, segs)
	for i := 0; i <= rings; i++ {
		for j := 0; j <= segs; j++ {
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / segs, Y: float32(i) / rings})
		}
	}
	if err := gltfTangents(&m); err != nil {
		t.Fatal(err)
	}
	b := testBuilt(m)
	regions := []ProtectRegion{{Center: math3d.Vec3{X: 1}, Radius: 0.3, Weight: 6}}
	if _, err := ApplyMeshModifiersProtected(context.Background(), b, MeshProcessOptions{DecimateRatio: 0.5}, regions); err != nil {
		t.Fatal(err)
	}
	out := b.Drawables[0].Parts[0].Mesh
	if len(out.Indices) >= len(m.Indices) {
		t.Fatalf("decimation kept %d of %d indices", len(out.Indices), len(m.Indices))
	}
	if len(out.Tangents) != len(out.Positions) {
		t.Fatalf("%d tangents for %d vertices", len(out.Tangents), len(out.Positions))
	}
	want := out
	want.Positions = slices.Clone(out.Positions)
	want.Normals = slices.Clone(out.Normals)
	want.UVs = slices.Clone(out.UVs)
	if err := gltfTangents(&want); err != nil {
		t.Fatal(err)
	}
	for i, tn := range out.Tangents {
		w := want.Tangents[i]
		if d := (math3d.Vec3{X: tn.X - w.X, Y: tn.Y - w.Y, Z: tn.Z - w.Z}).Len(); d > 1e-4 || tn.W != w.W {
			t.Fatalf("vertex %d tangent %v, want %v from the output positions", i, tn, w)
		}
	}
}
