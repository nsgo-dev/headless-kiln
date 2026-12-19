package sceneprojectbake

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestProtectedDecimationTangentsFollowOutput holds the tangents of a normal-mapped mesh decimated with a protected region to the ones its output positions give: the decimation runs on warped positions, whose tangential stretch would otherwise rotate them.
func TestProtectedDecimationTangentsFollowOutput(t *testing.T) {
	const rings, segs = 24, 48
	m := testSphere([3]float32{}, 1, rings, segs)
	for i := 0; i <= rings; i++ {
		for j := 0; j <= segs; j++ {
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / segs, Y: float32(i) / rings})
		}
	}
	if err := scenemesh.GltfTangents(&m); err != nil {
		t.Fatal(err)
	}
	b := testBuilt(m)
	regions := []scenemesh.ProtectRegion{{Center: math3d.Vec3{X: 1}, Radius: 0.3, Weight: 6}}
	if _, err := scenemeshops.ApplyMeshModifiersProtected(context.Background(), b, scenemesh.MeshProcessOptions{DecimateRatio: 0.5}, regions); err != nil {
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
	if err := scenemesh.GltfTangents(&want); err != nil {
		t.Fatal(err)
	}
	for i, tn := range out.Tangents {
		w := want.Tangents[i]
		if d := (math3d.Vec3{X: tn.X - w.X, Y: tn.Y - w.Y, Z: tn.Z - w.Z}).Len(); d > 1e-4 || tn.W != w.W {
			t.Fatalf("vertex %d tangent %v, want %v from the output positions", i, tn, w)
		}
	}
}
