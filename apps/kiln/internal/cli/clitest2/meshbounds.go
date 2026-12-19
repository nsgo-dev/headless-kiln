package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func MbndWriteTestBoxGLB(t *testing.T, path string, minP, maxP math3d.Vec3) {
	t.Helper()
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "crate",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}
