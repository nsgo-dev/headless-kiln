package scene

import (
	"sort"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// ModelCollider is a collision node of a model: a glTF node whose name suffix (such as -convcolonly) or extras.collider declares a physics collider, as NSGo Game's gltf.ParseNodeCollider reads it.
type ModelCollider struct {
	// Object is the scene object that loads the model; Node the glTF node's name.
	Object string
	Node   string
	// Kind is the collider's shape: trimesh, box, sphere, capsule or convex.
	Kind gltf.ColliderKind
	// Draw is whether the node's mesh is also drawn; collision-only nodes are not.
	Draw    bool
	Trigger bool
	// World is the node's world matrix and LocalBounds its mesh's bounds in the node's frame, from which NSGo Game fits box, sphere and capsule colliders.
	World       math3d.Mat4
	LocalBounds math3d.AABB
	// Tris are the node's triangles in world space, which trimesh and convex colliders are made from.
	Tris [][3][3]float64
}

// Colliders returns the collision nodes of the scene's models, by object ID and then glTF node order.
func (s *Scene) Colliders() []ModelCollider { return s.colliders }

// collectColliders finds the collision nodes of every model the scene loads, with their geometry at the rest pose. NSGo Game's scenemodel.Build already leaves collision-only nodes undrawn (nsgo-dev/nsgo-game#3867), so the drawables are left as they are; the geometry is read from the glTF meshes, placed by the nodes Build made.
func (s *Scene) collectColliders() {
	b := s.Built
	if b == nil || len(b.Models) == 0 {
		return
	}
	objs := make([]string, 0, len(b.Models))
	for id := range b.Models {
		objs = append(objs, id)
	}
	sort.Strings(objs)
	for _, obj := range objs {
		m := b.Models[obj]
		if m == nil || m.Doc == nil {
			continue
		}
		for ni, gn := range m.Doc.Nodes {
			if ni >= len(m.Nodes) || m.Nodes[ni] == nil || gn.Mesh < 0 || gn.Mesh >= len(m.Doc.Meshes) {
				continue
			}
			info, ok, err := gltf.ParseNodeCollider(gn)
			if err != nil || !ok {
				continue
			}
			c := ModelCollider{Object: obj, Node: gn.Name, Kind: info.Kind, Draw: info.Draw, Trigger: info.IsTrigger, World: m.Nodes[ni].WorldMatrix(), LocalBounds: math3d.AABBEmpty()}
			for _, prim := range m.Doc.Meshes[gn.Mesh].Primitives {
				if prim.Mode != gltf.ModeTriangles || len(prim.Positions) == 0 {
					continue
				}
				for _, p := range prim.Positions {
					c.LocalBounds = c.LocalBounds.ExpandPoint(p)
				}
				n := len(prim.Positions) / 3
				if len(prim.Indices) > 0 {
					n = len(prim.Indices) / 3
				}
				for t := range n {
					i0, i1, i2 := t*3, t*3+1, t*3+2
					if len(prim.Indices) > 0 {
						i0, i1, i2 = int(prim.Indices[t*3]), int(prim.Indices[t*3+1]), int(prim.Indices[t*3+2])
					}
					if i0 >= len(prim.Positions) || i1 >= len(prim.Positions) || i2 >= len(prim.Positions) {
						continue
					}
					var tri [3][3]float64
					for e, i := range [3]int{i0, i1, i2} {
						w := c.World.TransformPoint(prim.Positions[i])
						tri[e] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
					}
					c.Tris = append(c.Tris, tri)
				}
			}
			s.colliders = append(s.colliders, c)
		}
	}
}
