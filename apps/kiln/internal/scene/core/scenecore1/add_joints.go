package scenecore1

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// NewJoint is one unskinned joint AddJoints appends.
type NewJoint struct {
	Name string
	// Parent is the parent's node index, where an index at or past the file's node count names a joint added earlier in the same call; -1 makes the joint a root of every scene that lists a node it adopts, or of scene 0.
	Parent int
	// Local is the joint's rest transform relative to its parent.
	Local math3d.Transform
	// Adopt lists existing nodes that become the joint's children with their local transforms kept, so give an adopting joint the identity for them to stay in place.
	Adopt []int
}
