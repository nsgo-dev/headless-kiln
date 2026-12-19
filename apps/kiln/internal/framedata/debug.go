package framedata

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// DebugGLB draws the report's swept hitboxes, one translucent node per volume and active frame turning from yellow on the first active frame to red on the last, and each move's reach bounds as a faint blue box.
func DebugGLB(rep *Report) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	addShape := func(name string, s collision.Shape, col math3d.Vec4) error {
		verts, tris := s.Mesh()
		if len(verts) == 0 || len(tris) == 0 {
			return nil
		}
		node := scene3d.NewNode(name)
		if err := root.AddChild(node); err != nil {
			return err
		}
		built.Objects[name] = node
		id := uint32(len(built.Drawables) + 1)
		positions, normals, indices := flatMesh(verts, tris)
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				MeshID:     id,
				MaterialID: id,
				Material:   scenemodel.Material{Name: "mat_" + name, BaseColor: col, Roughness: 0.6, AlphaMode: render3d.AlphaBlend, DoubleSided: true},
			}},
		})
		return nil
	}
	for _, m := range rep.Moves {
		if len(m.Boxes) == 0 {
			continue
		}
		first, last := m.Boxes[0].Frame, m.Boxes[len(m.Boxes)-1].Frame
		for _, b := range m.Boxes {
			u := 0.0
			if last > first {
				u = float64(b.Frame-first) / float64(last-first)
			}
			col := math3d.Vec4{X: 0.95, Y: float32(0.85 * (1 - u)), Z: 0.05, W: 0.35}
			if err := addShape(fmt.Sprintf("framedata_%s_%03d_%s", m.Clip, b.Frame, b.Volume), boxShape(b), col); err != nil {
				return nil, err
			}
		}
		if r := m.Reach; r != nil {
			c, h := mul(add(r.Min, r.Max), 0.5), mul(sub(r.Max, r.Min), 0.5)
			s := collision.Shape{Kind: collision.Box, Center: vec(c), Axes: [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}, Half: vec(h)}
			if err := addShape("framedata_"+m.Clip+"_reach", s, math3d.Vec4{X: 0.1, Y: 0.4, Z: 0.95, W: 0.12}); err != nil {
				return nil, err
			}
		}
	}
	if len(built.Drawables) == 0 {
		return nil, errors.New("framedata debug glb: no move has active frames to draw")
	}
	built.Meshes, built.Materials = len(built.Drawables), len(built.Drawables)
	return sceneexportglb.EncodeGLBFull(built, nil)
}

// boxShape is b as a collision shape, whose mesh draws it.
func boxShape(b Box) collision.Shape {
	axes := quatAxes(b.Rotation)
	s := collision.Shape{Center: vec(b.Center), Axes: [3]cadcore.Vec3{vec(axes[0]), vec(axes[1]), vec(axes[2])}}
	switch b.Shape {
	case ShapeSphere:
		s.Kind, s.Radius = collision.Sphere, b.Radius
	case ShapeCapsule:
		s.Kind, s.Radius, s.HalfHeight = collision.Capsule, b.Radius, b.HalfHeight
	default:
		s.Kind, s.Half = collision.Box, vec(b.HalfExtents)
	}
	return s
}

func vec(v [3]float64) cadcore.Vec3 { return cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]} }

// flatMesh gives every triangle its own corners and face normal.
func flatMesh(verts []cadcore.Vec3, tris [][3]int) ([]math3d.Vec3, []math3d.Vec3, []uint32) {
	positions := make([]math3d.Vec3, 0, 3*len(tris))
	normals := make([]math3d.Vec3, 0, 3*len(tris))
	indices := make([]uint32, 0, 3*len(tris))
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		nv := math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
		for _, p := range []cadcore.Vec3{a, b, c} {
			indices = append(indices, uint32(len(positions)))
			positions = append(positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
			normals = append(normals, nv)
		}
	}
	return positions, normals, indices
}
