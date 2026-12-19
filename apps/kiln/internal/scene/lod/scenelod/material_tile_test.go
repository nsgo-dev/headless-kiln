package scenelod

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestTileProjectUV projects a 2 m x 1 m wall facing +Z and a 2 m x 0.5 m floor: each face's UVs span its size in repeats, the wall reads unmirrored with its top up, and the floor follows Z.
func TestTileProjectUV(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0}, {X: 2, Y: 0, Z: 0}, {X: 2, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0.5}, {X: 2, Y: 0, Z: 0.5}, {X: 2, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	res := TileProjectUV(m, math3d.Mat4Identity(), [2]float64{0.5, 0.25})
	if !res.PerCorner || len(res.UV2) != 12 {
		t.Fatalf("got %d UVs, per corner %v", len(res.UV2), res.PerCorner)
	}
	span := func(uvs []math3d.Vec2) (du, dv float32) {
		minU, maxU, minV, maxV := uvs[0].X, uvs[0].X, uvs[0].Y, uvs[0].Y
		for _, uv := range uvs {
			minU, maxU, minV, maxV = min(minU, uv.X), max(maxU, uv.X), min(minV, uv.Y), max(maxV, uv.Y)
		}
		return maxU - minU, maxV - minV
	}
	if du, dv := span(res.UV2[:6]); du != 4 || dv != 4 {
		t.Errorf("wall spans %v x %v repeats, want 4 x 4", du, dv)
	}
	if du, dv := span(res.UV2[6:]); du != 4 || dv != 2 {
		t.Errorf("floor spans %v x %v repeats, want 4 x 2", du, dv)
	}
	// Corner 1 is (2, 0) on the wall: right of corner 0 and below corner 2 in the image.
	if res.UV2[1].X <= res.UV2[0].X || res.UV2[1].Y <= res.UV2[2].Y {
		t.Errorf("wall UVs %v read mirrored or upside down", res.UV2[:3])
	}
}
