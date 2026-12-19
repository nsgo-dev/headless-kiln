package clitest1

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

// writeSkirtGLBSized is writeSkirtGLB with rings rings of segments vertices.
func WriteSkirtGLBSized(t *testing.T, path string, rings, segments int) {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	hips := scene3d.NewNode("Hips")
	hips.SetPosition(math3d.Vec3{Y: 1})
	_ = root.AddChild(hips)
	left := scene3d.NewNode("LeftUpLeg")
	left.SetPosition(math3d.Vec3{X: 0.1, Y: -0.05})
	_ = hips.AddChild(left)
	right := scene3d.NewNode("RightUpLeg")
	right.SetPosition(math3d.Vec3{X: -0.1, Y: -0.05})
	_ = hips.AddChild(right)
	joints := []*scene3d.Node{hips, left, right}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "skirt", Joints: joints, InverseBind: ibms}

	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := range rings {
		t := float64(r) / float64(rings-1)
		radius, y := 0.15+0.15*t, 1-0.5*t
		h := float32(max(1-2*t, 0))
		for s := range segments {
			a := 2 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(a), math.Sin(a)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(radius * c), Y: float32(y), Z: float32(radius * sn)})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(c), Z: float32(sn)})
			l := float32(0.5)
			if c > 1e-6 {
				l = 1
			} else if c < -1e-6 {
				l = 0
			}
			ps.Joints = append(ps.Joints, [4]uint16{0, 1, 2})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: h, Y: (1 - h) * l, Z: (1 - h) * (1 - l)})
		}
	}
	for r := range rings - 1 {
		for s := range segments {
			a, b, n := uint32(r*segments+s), uint32(r*segments+(s+1)%segments), uint32(segments)
			m.Indices = append(m.Indices, a, a+n, b, b, a+n, b+n)
		}
	}
	meshNode := scene3d.NewNode("skirt")
	_ = root.AddChild(meshNode)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{
				Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8},
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull(skirt): %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// testClosedCylinder is a capped cylinder of the given radius along +Y from y0 to y1, sixteen segments round, wound outward.
func InternalTestClosedCylinder(radius, y0, y1 float32) render3d.Mesh {
	const seg = 16
	var m render3d.Mesh
	for _, y := range []float32{y0, y1} {
		for s := range seg {
			a := 2 * math.Pi * float64(s) / seg
			m.Positions = append(m.Positions, math3d.Vec3{X: radius * float32(math.Cos(a)), Y: y, Z: radius * float32(math.Sin(a))})
		}
	}
	bot, top := uint32(len(m.Positions)), uint32(len(m.Positions)+1)
	m.Positions = append(m.Positions, math3d.Vec3{Y: y0}, math3d.Vec3{Y: y1})
	for s := range uint32(seg) {
		a, b := s, (s+1)%seg
		m.Indices = append(m.Indices, a, a+seg, b, b, a+seg, b+seg, bot, a, b, top, b+seg, a+seg)
	}
	return m
}
