package scenecore2

import "github.com/nsgo-dev/nsgo-game/pkg/math3d"

// LeafTail is where a bone with no child to end it ends, in its own frame: a point as far from its joint as the joint is from its parent, rest being the joint's rest transform under that parent, or its place in the scene when it has none (root). Blender's glTF exporter points a bone along its joint's own +Y, so the tail lies there when the parent's +Y points at the joint. A joint of a rig that keeps the world's axes, as kiln rig fits one by default, has a +Y that says nothing of where its bone goes, so there the tail carries on the way the parent runs.
func LeafTail(rest math3d.Transform, root bool) math3d.Vec3 {
	l := rest.Pos.Len()
	if l < 1e-6 {
		return math3d.Vec3{Y: 0.1}
	}
	if root || PointsAlongY(rest) {
		return math3d.Vec3{Y: l}
	}
	return rest.Rot.Norm().Inverse().RotateVec3(rest.Pos)
}

// PointsAlongY reports whether the parent of a joint with rest transform rest points its +Y at the joint, within about 45 degrees, as the joints of a rig that point along their bones do.
func PointsAlongY(rest math3d.Transform) bool { return rest.Pos.Y > 0.7*rest.Pos.Len() }
