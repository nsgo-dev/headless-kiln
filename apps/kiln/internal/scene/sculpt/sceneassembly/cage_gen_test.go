package sceneassembly

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestCageBuildLocalBumpNoOverInflation(t *testing.T) {
	// Build a subdivided planar grid (5x5 vertices) as low-poly and a high-poly copy with
	// a localized 0.12m bump only at the center vertex, leaving the boundary flush.
	makeGrid := func(name string, bumpCenter float32) *scenemodel.Built {
		const n = 5
		positions := make([]math3d.Vec3, 0, n*n)
		normals := make([]math3d.Vec3, 0, n*n)
		uvs := make([]math3d.Vec2, 0, n*n)
		for z := range n {
			for x := range n {
				fx := float32(x)/float32(n-1) - 0.5
				fz := float32(z)/float32(n-1) - 0.5
				fy := float32(0)
				if x == 2 && z == 2 {
					fy = bumpCenter
				}
				positions = append(positions, math3d.Vec3{X: fx, Y: fy, Z: fz})
				normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
				uvs = append(uvs, math3d.Vec2{X: float32(x) / float32(n-1), Y: float32(z) / float32(n-1)})
			}
		}
		var indices []uint32
		for z := range n - 1 {
			for x := range n - 1 {
				i0 := uint32(z*n + x)
				i1 := uint32(z*n + x + 1)
				i2 := uint32((z+1)*n + x)
				i3 := uint32((z+1)*n + x + 1)
				// Upward (+Y) winding: (i0, i2, i1) and (i1, i2, i3).
				indices = append(indices, i0, i2, i1, i1, i2, i3)
			}
		}
		node := scene3d.NewNode(name)
		root := scene3d.NewNode("main")
		_ = root.AddChild(node)
		return &scenemodel.Built{
			Layers: map[string]*scene3d.Node{"main": root},
			Drawables: []*scenemodel.Drawable{{
				Node:   node,
				Object: name,
				Parts: []scenemodel.Part{{
					Mesh: render3d.Mesh{
						Positions: positions,
						Normals:   normals,
						UVs:       uvs,
						Indices:   indices,
					},
					Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
				}},
			}},
		}
	}

	low := makeGrid("low_grid", 0)
	high := makeGrid("high_grid", 0.12)
	rep, err := BuildBakeCage(low, BakeCageOptions{
		High:      high,
		Padding:   0.005,
		Smooth:    1,
		SmoothSet: true,
	})
	if err != nil {
		t.Fatalf("BuildBakeCage local bump: %v", err)
	}
	if rep.EnclosedHighVertsPct == nil || *rep.EnclosedHighVertsPct < 99.99 {
		t.Fatalf("expected 100%% high-poly enclosure, got %v", rep.EnclosedHighVertsPct)
	}
	if rep.MinOffset >= rep.MeanOffset || rep.MeanOffset >= rep.MaxOffset {
		t.Fatalf("expected localized variable offsets (min < mean < max), got min=%.4f mean=%.4f max=%.4f",
			rep.MinOffset, rep.MeanOffset, rep.MaxOffset)
	}
	if rep.MinOffset > 0.02 {
		t.Fatalf("expected outer vertices to stay close to padding (<= 0.02), got minOffset=%.4f", rep.MinOffset)
	}
	if rep.MaxOffset < 0.1249 {
		t.Fatalf("expected center bump offset >= 0.1249, got maxOffset=%.6f", rep.MaxOffset)
	}
}
