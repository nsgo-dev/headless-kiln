package scenecore3

// RigTransform is the similarity p' = Shift + Scale * Rotation * p applied to every world-space point of a model.
type RigTransform struct {
	// Scale is the uniform factor, > 0.
	Scale float64
	// Rotation is a unit quaternion (x, y, z, w); the zero value means identity.
	Rotation [4]float64
	// Shift is the world translation applied after scale and rotation.
	Shift [3]float64
}
