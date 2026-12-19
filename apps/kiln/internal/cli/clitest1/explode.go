package clitest1

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func MexpWriteTestAssemblyGLB(t *testing.T, path string) {
	t.Helper()
	makeBox := func(cx float32) render3d.Mesh {
		half := float32(0.5)
		type faceSpec struct {
			n math3d.Vec3
			p [4]math3d.Vec3
		}
		faces := []faceSpec{
			{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
			{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
			{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
			{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
			{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
			{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
		}
		m := render3d.Mesh{}
		for _, f := range faces {
			base := uint32(len(m.Positions))
			for i := range 4 {
				p := f.p[i]
				m.Positions = append(m.Positions, math3d.Vec3{X: p.X + cx, Y: p.Y, Z: p.Z})
				m.Normals = append(m.Normals, f.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
		return m
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("assembly")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"assembly": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "assembly",
				Parts: []scenemodel.Part{
					{
						Mesh:       makeBox(-1.5),
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "left_mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
					{
						Mesh:       makeBox(1.5),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "right_mat",
							BaseColor: math3d.Vec4{X: 0.3, Y: 0.5, Z: 0.8, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test assembly glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test assembly glb: %v", err)
	}
}
