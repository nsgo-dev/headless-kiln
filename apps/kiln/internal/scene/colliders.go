package scene

import (
	"slices"
	"sort"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

// Colliders returns the collision nodes of the scene's models, in the order the scene draws them.
func (s *Scene) Colliders() []ModelCollider { return s.colliders }

// separateColliders finds the collision nodes of every model the scene loads and takes the collision-only ones out of the drawables: the glTF convention, which NSGo Game's gltf.Document.DrawableNodes follows, keeps them out of sight, though scenemodel.Build draws them.
func (s *Scene) separateColliders() {
	b := s.Built
	if b == nil || len(b.Models) == 0 {
		return
	}
	type found struct {
		c    ModelCollider
		hide bool
	}
	byNode := map[*scenemodel.Drawable]*found{}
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
			if ni >= len(m.Nodes) || m.Nodes[ni] == nil {
				continue
			}
			info, ok, err := gltf.ParseNodeCollider(gn)
			if err != nil || !ok {
				continue
			}
			for _, d := range b.Drawables {
				if d != nil && d.Node == m.Nodes[ni] {
					byNode[d] = &found{c: ModelCollider{Object: obj, Node: gn.Name, Kind: info.Kind, Draw: info.Draw, Trigger: info.IsTrigger}, hide: !info.Draw}
				}
			}
		}
	}
	if len(byNode) == 0 {
		return
	}
	var jm []math3d.Mat4
	kept := b.Drawables[:0:0]
	for _, d := range b.Drawables {
		f := byNode[d]
		if f == nil {
			kept = append(kept, d)
			continue
		}
		f.c.World = d.Node.WorldMatrix()
		f.c.LocalBounds = math3d.AABBEmpty()
		for pi := range d.Parts {
			mesh := d.Parts[pi].Mesh
			if pb := mesh.Bounds(); !pb.Empty() {
				f.c.LocalBounds = f.c.LocalBounds.Union(pb)
			}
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
				var tri [3][3]float64
				for e, i := range [3]int{i0, i1, i2} {
					tri[e] = [3]float64{float64(world[i].X), float64(world[i].Y), float64(world[i].Z)}
				}
				f.c.Tris = append(f.c.Tris, tri)
			}
		}
		s.colliders = append(s.colliders, f.c)
		if !f.hide {
			kept = append(kept, d)
		}
	}
	b.Drawables = slices.Clip(kept)
}
