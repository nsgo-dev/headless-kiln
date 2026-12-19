package clispatial

// ClipPhysics is the clip operation that corrects a clip's physics.
const ClipPhysics = "physics"

func init() {
	ClipFlags[ClipPhysics] = []string{"clips", "map", "blend", "gravity", "ground", "mass", "ragdoll", "only", "strength"}
}
