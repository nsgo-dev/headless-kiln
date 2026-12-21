package sceneassembly

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeTestBuilt places each mesh as its own drawable, named by names.
func bakeTestBuilt(names []string, meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	for i, m := range meshes {
		n := scene3d.NewNode(names[i])
		_ = root.AddChild(n)
		b.Objects[names[i]] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: names[i], Parts: []scenemodel.Part{{
			Mesh:       m,
			MeshID:     uint32(i + 1),
			Material:   scenemodel.Material{Name: names[i], BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1}, Roughness: 0.5},
			MaterialID: uint32(i + 1),
		}}})
	}
	b.Meshes, b.Materials = len(meshes), len(meshes)
	return b
}

// bakeTestSphere is a UV sphere of radius r centred at c with slices x stacks quads and equirectangular UVs, its radius bumped by bump*sin(k*theta)*sin(k*phi).
func bakeTestSphere(c math3d.Vec3, r, bump float32, k, slices, stacks int) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= stacks; j++ {
		phi := math.Pi * float64(j) / float64(stacks)
		for i := 0; i <= slices; i++ {
			theta := 2 * math.Pi * float64(i) / float64(slices)
			dir := math3d.Vec3{X: float32(math.Sin(phi) * math.Cos(theta)), Y: float32(math.Cos(phi)), Z: float32(math.Sin(phi) * math.Sin(theta))}
			rr := r + bump*float32(math.Sin(float64(k)*theta)*math.Sin(float64(k)*phi))
			m.Positions = append(m.Positions, math3d.Vec3{X: c.X + rr*dir.X, Y: c.Y + rr*dir.Y, Z: c.Z + rr*dir.Z})
			m.Normals = append(m.Normals, dir)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i) / float32(slices), Y: float32(j) / float32(stacks)})
		}
	}
	row := uint32(slices + 1)
	for j := range uint32(stacks) {
		for i := range uint32(slices) {
			a, b := j*row+i, j*row+i+1
			c, d := (j+1)*row+i, (j+1)*row+i+1
			m.Indices = append(m.Indices, a, b, c, b, d, c)
		}
	}
	return m
}

// bakeTestBox is an axis-aligned box from lo to hi with per-face normals and UVs.
func bakeTestBox(lo, hi math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	faces := [6][4]math3d.Vec3{
		{{X: hi.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}, {X: hi.X, Y: lo.Y, Z: hi.Z}},
		{{X: lo.X, Y: lo.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: lo.Z}, {X: lo.X, Y: lo.Y, Z: lo.Z}},
		{{X: lo.X, Y: hi.Y, Z: lo.Z}, {X: lo.X, Y: hi.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}},
		{{X: lo.X, Y: lo.Y, Z: hi.Z}, {X: lo.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: lo.Y, Z: hi.Z}},
		{{X: hi.X, Y: lo.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: hi.Z}, {X: lo.X, Y: lo.Y, Z: hi.Z}},
		{{X: lo.X, Y: lo.Y, Z: lo.Z}, {X: lo.X, Y: hi.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}, {X: hi.X, Y: lo.Y, Z: lo.Z}},
	}
	for f, q := range faces {
		e1, e2 := q[1].Sub(q[0]), q[3].Sub(q[0])
		n := e1.Cross(e2).Norm()
		base := uint32(len(m.Positions))
		for k, p := range q {
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: (float32(f) + float32(k&1)) / 6, Y: float32(k >> 1)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// bakeTestScenes returns a bumpy high-poly sphere beside a pillar that occludes it, and the smooth low-poly sphere it bakes onto.
func bakeTestScenes() (high, low *scenemodel.Built) {
	high = bakeTestBuilt([]string{"ball_high", "pillar_high"},
		bakeTestSphere(math3d.Vec3{}, 1, 0.04, 9, 96, 48),
		bakeTestBox(math3d.Vec3{X: 1.15, Y: -1, Z: -0.4}, math3d.Vec3{X: 1.6, Y: 1, Z: 0.4}))
	low = bakeTestBuilt([]string{"ball_low"}, bakeTestSphere(math3d.Vec3{}, 1, 0, 0, 24, 12))
	return high, low
}

// addBakeTestLight lights b with a shadow-casting point light above and to the side of the sphere.
func addBakeTestLight(b *scenemodel.Built) {
	n := scene3d.NewNode("lamp")
	n.SetPosition(math3d.Vec3{X: 2.5, Y: 2, Z: 1.5})
	_ = b.Layers["main"].AddChild(n)
	intensity := float32(4)
	b.Lights = append(b.Lights, &scenemodel.Light{Node: n, Object: "lamp", Doc: sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: &intensity, Shadows: true}})
}
