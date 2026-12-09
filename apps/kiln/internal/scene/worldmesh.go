package scene

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// WorldMesh is the triangles an object draws at the current pose, in world space, with vertices welded by position as AnalyzeTopology welds them.
type WorldMesh struct {
	Object string
	Verts  [][3]float64
	Tris   [][3]int32
}

// worldMeshBuilder welds the triangles of one or more drawables into a WorldMesh.
type worldMeshBuilder struct {
	m     WorldMesh
	index map[quantVert]int32
}

func (b *worldMeshBuilder) add(d *scenemodel.Drawable) {
	if b.index == nil {
		b.index = make(map[quantVert]int32)
	}
	intern := func(p math3d.Vec3) int32 {
		k := quantizeWorld(p)
		if i, ok := b.index[k]; ok {
			return i
		}
		i := int32(len(b.m.Verts))
		b.index[k] = i
		b.m.Verts = append(b.m.Verts, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		return i
	}
	var jm []math3d.Mat4
	for pi := range d.Parts {
		mesh := d.Parts[pi].Mesh
		world := partWorldPositions(d, pi, &jm)
		n := len(world) / 3
		if len(mesh.Indices) >= 3 {
			n = len(mesh.Indices) / 3
		}
		for t := range n {
			i0, i1, i2 := t*3, t*3+1, t*3+2
			if len(mesh.Indices) >= 3 {
				i0, i1, i2 = int(mesh.Indices[t*3]), int(mesh.Indices[t*3+1]), int(mesh.Indices[t*3+2])
			}
			if i0 >= len(world) || i1 >= len(world) || i2 >= len(world) {
				continue
			}
			v0, v1, v2 := intern(world[i0]), intern(world[i1]), intern(world[i2])
			if v0 == v1 || v1 == v2 || v2 == v0 {
				continue
			}
			b.m.Tris = append(b.m.Tris, [3]int32{v0, v1, v2})
		}
	}
}

// WorldMeshes returns one WorldMesh per visible object that draws triangles, owned as AnalyzeTopology owns them (the drawable's object, else its node's name), in the order the scene first draws each.
func WorldMeshes(s *Scene) []WorldMesh {
	if s == nil || s.Built == nil {
		return nil
	}
	var order []string
	byObj := make(map[string]*worldMeshBuilder)
	for _, d := range s.Built.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if id == "" {
			continue
		}
		b := byObj[id]
		if b == nil {
			b = &worldMeshBuilder{m: WorldMesh{Object: id}}
			byObj[id] = b
			order = append(order, id)
		}
		b.add(d)
	}
	out := make([]WorldMesh, 0, len(order))
	for _, id := range order {
		if m := byObj[id].m; len(m.Tris) > 0 {
			out = append(out, m)
		}
	}
	return out
}

// SubtreeMesh returns the visible triangles of object id and every object under it, and the object's world position, which stands in for an empty pivot that draws nothing.
func SubtreeMesh(s *Scene, id string) (WorldMesh, Vec, error) {
	if s == nil || s.Built == nil {
		return WorldMesh{}, Vec{}, fmt.Errorf("scene is not built")
	}
	root := s.Built.Objects[id]
	if root == nil {
		return WorldMesh{}, Vec{}, fmt.Errorf("unknown object id %q", id)
	}
	b := worldMeshBuilder{m: WorldMesh{Object: id}}
	for _, d := range s.Built.Drawables {
		if d != nil && d.Node != nil && nodeChainVisible(d.Node) && isDescendantOrSelf(d.Node, root) {
			b.add(d)
		}
	}
	p := root.WorldTransform().Pos
	return b.m, Vec{float64(p.X), float64(p.Y), float64(p.Z)}, nil
}
