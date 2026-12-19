package clitest3

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteTestGLB(t *testing.T, path, name string, m render3d.Mesh, vc []math3d.Vec4) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:         m,
				MeshID:       1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
				MaterialID:   1,
				VertexColors: vc,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull(%s): %v", name, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

// testTube is an open tube of the given radius along +Y from 0 to 2, eight segments round with rings every 0.25 m and radial normals.
func InternalTestTube(radius float32) render3d.Mesh {
	var m render3d.Mesh
	for r := range 9 {
		for s := range 8 {
			a := 2 * math.Pi * float64(s) / 8
			c, sn := float32(math.Cos(a)), float32(math.Sin(a))
			m.Positions = append(m.Positions, math3d.Vec3{X: radius * c, Y: float32(r) * 0.25, Z: radius * sn})
			m.Normals = append(m.Normals, math3d.Vec3{X: c, Z: sn})
		}
	}
	for r := range 8 {
		for s := range 8 {
			a, b := uint32(r*8+s), uint32(r*8+(s+1)%8)
			m.Indices = append(m.Indices, a, a+8, b, b, a+8, b+8)
		}
	}
	return m
}
