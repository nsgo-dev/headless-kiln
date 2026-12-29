package sceneworldmesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// WorldMesh is the triangles an object draws at the current pose, in world space, with vertices welded by position unless a caller requests the original cloth topology.
type WorldMesh struct {
	Object string
	Verts  [][3]float64
	Tris   [][3]int32
}

// worldMeshBuilder welds the triangles of one or more drawables into a WorldMesh.
type WorldMeshBuilder struct {
	M     WorldMesh `json:"-" yaml:"-" xml:"-"`
	index map[scenecore3.QuantVert]int32
	// triParts, when non-nil, receives the part each triangle of m comes from.
	TriParts *[]*scenemodel.Part `json:"-" yaml:"-" xml:"-"`
	// TriVerts, when non-nil, receives the vertices of that part each triangle of m joins.
	TriVerts *[][3]int32 `json:"-" yaml:"-" xml:"-"`
}

func (b *WorldMeshBuilder) Add(d *scenemodel.Drawable) {
	if b.index == nil {
		b.index = make(map[scenecore3.QuantVert]int32)
	}
	intern := func(p math3d.Vec3) int32 {
		k := scenecore5.QuantizeWorld(p)
		if i, ok := b.index[k]; ok {
			return i
		}
		i := int32(len(b.M.Verts))
		b.index[k] = i
		b.M.Verts = append(b.M.Verts, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		return i
	}
	var jm []math3d.Mat4
	for pi := range d.Parts {
		mesh := d.Parts[pi].Mesh
		world := scenecore6.PartWorldPositions(d, pi, &jm)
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
			b.M.Tris = append(b.M.Tris, [3]int32{v0, v1, v2})
			if b.TriParts != nil {
				*b.TriParts = append(*b.TriParts, &d.Parts[pi])
			}
			if b.TriVerts != nil {
				*b.TriVerts = append(*b.TriVerts, [3]int32{int32(i0), int32(i1), int32(i2)})
			}
		}
	}
}

// ClothWorldMesh preserves the original grid indices, including collapsed faces. Position welding would make the reported face IDs change during playback.
func ClothWorldMesh(c *scenemodel.Cloth) WorldMesh {
	d := c.Drawable
	if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || len(d.Parts) != 1 {
		return WorldMesh{}
	}
	var joints []math3d.Mat4
	positions := scenecore6.PartWorldPositions(d, 0, &joints)
	indices := d.Parts[0].Mesh.Indices
	m := WorldMesh{Object: c.Object, Verts: make([][3]float64, len(positions)), Tris: make([][3]int32, len(indices)/3)}
	for i, v := range positions {
		m.Verts[i] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	for i := range m.Tris {
		m.Tris[i] = [3]int32{int32(indices[3*i]), int32(indices[3*i+1]), int32(indices[3*i+2])}
	}
	return m
}
