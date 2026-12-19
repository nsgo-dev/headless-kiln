package scenetextureatlas

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestLODUVTransferPrefersSourceIsland puts a coarse vertex on a seam between two source islands and checks it takes its new UV from the island its own source UV names.
func TestLODUVTransferPrefersSourceIsland(t *testing.T) {
	pos := []math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	idx := []uint32{0, 1, 2, 3, 4, 5}
	src := render3d.Mesh{Positions: pos, Indices: idx, UVs: []math3d.Vec2{{X: 0, Y: 0}, {X: 0.4, Y: 0}, {X: 0.4, Y: 0.4}, {X: 0.6, Y: 0}, {X: 1, Y: 0.4}, {X: 0.6, Y: 0.4}}}
	fine := render3d.Mesh{Positions: pos, Indices: idx, UVs: []math3d.Vec2{{X: 0, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 1}, {X: 0.5, Y: 0}, {X: 1, Y: 0.5}, {X: 0.5, Y: 0.5}}}
	tr := newLODUVTransfer(src, fine)
	seam := math3d.Vec3{X: 0.5, Y: 0.5}
	for _, tc := range []struct {
		name     string
		src, out math3d.Vec2
	}{
		{"first island", math3d.Vec2{X: 0.2, Y: 0.2}, math3d.Vec2{X: 0.25, Y: 0.75}},
		{"second island", math3d.Vec2{X: 0.8, Y: 0.2}, math3d.Vec2{X: 0.75, Y: 0.25}},
	} {
		got := tr.Transfer(render3d.Mesh{Positions: []math3d.Vec3{seam}, UVs: []math3d.Vec2{tc.src}})
		if scenecore2.UvDistSq(got[0], tc.out) > 1e-10 {
			t.Errorf("%s: UV = %v, want %v", tc.name, got[0], tc.out)
		}
	}
}
