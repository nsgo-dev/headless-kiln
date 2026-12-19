package cadcore

// The compiler builds in kiln's +Y-up frame. A file declared up: z is read through the rotation taking +Z to +Y, (x, y, z) -> (x, z, -y), so every point, extent, axis and rotation the author writes keeps its meaning and the result is the same solid stood up the way glTF expects. Face and selector names such as top, bottom and front mean up, down and toward the viewer in either frame, so only signed axis names need mapping.

// zUpToY and yToZUp are the rotations between a Z-up file's frame and kiln's.
var (
	ZUpToY = Mat4{{1, 0, 0, 0}, {0, 0, 1, 0}, {0, -1, 0, 0}, {0, 0, 0, 1}}
	YToZUp = Mat4{{1, 0, 0, 0}, {0, 0, -1, 0}, {0, 1, 0, 0}, {0, 0, 0, 1}}
)

// yOnto is the exact rotation taking +Y onto the axis-aligned unit vector d.
func YOnto(d Vec3) Mat4 {
	switch {
	case d.X > 0.5:
		return Mat4{{0, 1, 0, 0}, {-1, 0, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	case d.X < -0.5:
		return Mat4{{0, -1, 0, 0}, {1, 0, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	case d.Z > 0.5:
		return Mat4{{1, 0, 0, 0}, {0, 0, -1, 0}, {0, 1, 0, 0}, {0, 0, 0, 1}}
	case d.Z < -0.5:
		return Mat4{{1, 0, 0, 0}, {0, 0, 1, 0}, {0, -1, 0, 0}, {0, 0, 0, 1}}
	case d.Y < -0.5:
		return Mat4{{1, 0, 0, 0}, {0, -1, 0, 0}, {0, 0, -1, 0}, {0, 0, 0, 1}}
	}
	return Mat4Identity()
}
