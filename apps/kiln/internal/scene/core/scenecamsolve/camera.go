// Package scenecamsolve matches a pinhole camera to a perspective reference image, as kiln reference -perspective does: from vanishing lines by the two- or three-vanishing-point construction of Guillou, Meneveaux, Maisel and Bouatouch (2000), or from 2D to 3D point correspondences by the normalized direct linear transform (Hartley and Zisserman, Multiple View Geometry, 2nd ed., algorithm 7.1) refined by damped Gauss-Newton on the reprojection error. It imports only the standard library.
package scenecamsolve

import (
	"math"
)

// Camera is a pinhole camera with square pixels and no skew. Image coordinates are pixels from the image's top-left corner, x right and y down, counting pixel edges, so a pixel's centre is at +0.5.
type Camera struct {
	// Focal is the focal length in pixels.
	Focal float64
	// Principal is where the optical axis meets the image.
	Principal [2]float64
	// Right, Up and Forward are the camera's unit axes in world space, a right-handed frame: Right x Up is the backward direction, -Forward.
	Right, Up, Forward [3]float64
	Position           [3]float64
}

// rot is the world-to-camera rotation whose rows are the camera's right, up and backward axes.
func (c Camera) rot() mat3 { return mat3{c.Right, c.Up, scale(c.Forward, -1)} }

func cameraFrom(f float64, pp vec2, rot mat3, pos vec3) Camera {
	return Camera{Focal: f, Principal: pp, Right: rot[0], Up: rot[1], Forward: scale(rot[2], -1), Position: pos}
}

// Project is the image point of world point p and its depth along Forward; a point at or behind the camera has a depth that is not positive and no meaningful image point.
func (c Camera) Project(p [3]float64) ([2]float64, float64) {
	return project(c.Focal, c.Principal, c.rot(), c.Position, p)
}

func project(f float64, pp vec2, rot mat3, pos, p vec3) (vec2, float64) {
	q := mulMV(rot, sub(p, pos))
	z := -q[2]
	return vec2{pp[0] + f*q[0]/z, pp[1] - f*q[1]/z}, z
}

// Ray is the world direction from the camera through image point px, scaled so its component along Forward is 1.
func (c Camera) Ray(px [2]float64) [3]float64 {
	return add(add(scale(c.Right, (px[0]-c.Principal[0])/c.Focal), scale(c.Up, (c.Principal[1]-px[1])/c.Focal)), c.Forward)
}

// FOV is the vertical field of view, in degrees, of an image h pixels tall.
func (c Camera) FOV(h int) float64 {
	return 2 * math.Atan(float64(h)/(2*c.Focal)) * 180 / math.Pi
}

// Euler is the camera's rotation as a scene object's rotX, rotY and rotZ in radians, applied in that order about fixed axes (the rotation Rz Ry Rx), of an object whose local +X is Right, +Y Up and -Z Forward.
func (c Camera) Euler() [3]float64 {
	// The object's local-to-world matrix has the camera's right, up and backward axes as columns.
	m := transpose(c.rot())
	sy := max(-1, min(1, -m[2][0]))
	ry := math.Asin(sy)
	if math.Hypot(m[2][1], m[2][2]) < 1e-9 {
		// Gimbal lock: rotY is ±90°, and rotZ folds into rotX.
		return [3]float64{math.Atan2(-m[1][2], m[1][1]), ry, 0}
	}
	return [3]float64{math.Atan2(m[2][1], m[2][2]), ry, math.Atan2(m[1][0], m[0][0])}
}

// EulerAxes is the right, up and forward axes of an object rotated by rotX, rotY and rotZ (rad), applied in that order about fixed axes: the inverse of Camera.Euler.
func EulerAxes(rot [3]float64) (right, up, forward [3]float64) {
	sa, ca := math.Sincos(rot[0])
	sb, cb := math.Sincos(rot[1])
	sc, cc := math.Sincos(rot[2])
	rx := mat3{{1, 0, 0}, {0, ca, -sa}, {0, sa, ca}}
	ry := mat3{{cb, 0, sb}, {0, 1, 0}, {-sb, 0, cb}}
	rz := mat3{{cc, -sc, 0}, {sc, cc, 0}, {0, 0, 1}}
	m := mulMM(rz, mulMM(ry, rx))
	t := transpose(m)
	return t[0], t[1], scale(t[2], -1)
}

// Quat is the camera's rotation as a unit quaternion (x, y, z, w) taking the object's local axes to the camera's.
func (c Camera) Quat() [4]float64 {
	m := transpose(c.rot())
	tr := m[0][0] + m[1][1] + m[2][2]
	var x, y, z, w float64
	switch {
	case tr > 0:
		s := 2 * math.Sqrt(1+tr)
		w, x, y, z = s/4, (m[2][1]-m[1][2])/s, (m[0][2]-m[2][0])/s, (m[1][0]-m[0][1])/s
	case m[0][0] > m[1][1] && m[0][0] > m[2][2]:
		s := 2 * math.Sqrt(1+m[0][0]-m[1][1]-m[2][2])
		w, x, y, z = (m[2][1]-m[1][2])/s, s/4, (m[0][1]+m[1][0])/s, (m[0][2]+m[2][0])/s
	case m[1][1] > m[2][2]:
		s := 2 * math.Sqrt(1+m[1][1]-m[0][0]-m[2][2])
		w, x, y, z = (m[0][2]-m[2][0])/s, (m[0][1]+m[1][0])/s, s/4, (m[1][2]+m[2][1])/s
	default:
		s := 2 * math.Sqrt(1+m[2][2]-m[0][0]-m[1][1])
		w, x, y, z = (m[1][0]-m[0][1])/s, (m[0][2]+m[2][0])/s, (m[1][2]+m[2][1])/s, s/4
	}
	if w < 0 {
		x, y, z, w = -x, -y, -z, -w
	}
	return [4]float64{x, y, z, w}
}

// RotationAngle is the angle, in degrees, of the rotation between the orientations of cameras a and b.
func RotationAngle(a, b Camera) float64 { return angleBetween(a.rot(), b.rot()) * 180 / math.Pi }

// Residual is how far one input misses the solved camera, in pixels: a vanishing line's endpoints from the line through its vanishing point, a scale point from its axis's image, or a correspondence's pixel from its point's projection.
type Residual struct {
	// Kind is "line", "scale" or "point".
	Kind string `json:"kind"`
	// Axis is the world axis of a line or of the scale, "x", "y" or "z".
	Axis string `json:"axis,omitempty"`
	// Index is the input's index among those of its kind (and axis).
	Index  int     `json:"index"`
	Pixels float64 `json:"pixels"`
}

// Solution is a solved camera with how well it fits its inputs.
type Solution struct {
	Camera Camera
	// Method is "vanishing" or "points".
	Method string
	// Vanishing is each axis's vanishing point, for the axes the lines gave.
	Vanishing [3]*[2]float64
	// Scaled reports whether a known length set the camera's distance; without one the origin is UnscaledDistance from the camera.
	Scaled bool
	// PrincipalSolved reports whether the principal point was solved, from three vanishing points, rather than given or the image's centre.
	PrincipalSolved bool
	Residuals       []Residual
	// RMS and Max summarise the residuals in pixels.
	RMS, Max float64
}

// UnscaledDistance is how far from the camera, in world units, the origin is placed when no known length gives the scale.
const UnscaledDistance = 10

// AxisName is the name of world axis a, 0 to 2.
func AxisName(a int) string { return string(rune('x' + a)) }

func (s *Solution) summarise() {
	sum := 0.0
	for _, r := range s.Residuals {
		sum += r.Pixels * r.Pixels
		s.Max = max(s.Max, r.Pixels)
	}
	if len(s.Residuals) > 0 {
		s.RMS = math.Sqrt(sum / float64(len(s.Residuals)))
	}
}
