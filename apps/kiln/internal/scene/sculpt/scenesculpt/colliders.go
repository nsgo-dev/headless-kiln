package scenesculpt

import (
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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
