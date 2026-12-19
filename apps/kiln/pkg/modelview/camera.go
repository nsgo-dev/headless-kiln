package modelview

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const (
	// DefaultAzimuth is the default horizontal 3/4 orbit angle in degrees (0 faces +Z front, 90 faces +X right).
	DefaultAzimuth float32 = 35
	// DefaultElevation is the default vertical 3/4 elevation angle in degrees.
	DefaultElevation float32 = 20
	// DefaultFOV is the default vertical field of view in degrees (matching Kiln).
	DefaultFOV float32 = 40
	// DefaultSpinSpeed is the default turntable spin rate in degrees per second.
	DefaultSpinSpeed float32 = 30
	// MaxElevation clamps orbit pitch slightly short of straight up/down to prevent gimbal flips.
	MaxElevation float32 = 89
	// MinDistance is the closest allowed orbit distance, small enough for millimetre CAD parts.
	MinDistance float32 = 1e-4
	// MaxDistance is the farthest allowed orbit distance.
	MaxDistance float32 = 50000

	orbitDegreesPerPoint float32 = 0.45
	wheelZoomRate        float64 = 0.0025
)

// DefaultAngle is the standard 3/4 viewing angle in degrees.
var DefaultAngle = Angle{
	Azimuth:   DefaultAzimuth,
	Elevation: DefaultElevation,
}

// Angle is a spherical viewing direction around a model in degrees.
// Azimuth 0 faces +Z (front) and increases counter-clockwise around +Y
// (90 faces +X right, matching kiln.OrbitCamera). Elevation is clamped to
// [-MaxElevation, MaxElevation] degrees (positive looks down from above).
type Angle struct {
	Azimuth   float32
	Elevation float32
}

// Normalized returns a with finite values, Elevation clamped to [-MaxElevation, MaxElevation],
// and Azimuth wrapped into (-180, 180].
func (a Angle) Normalized() Angle {
	az := float64(a.Azimuth)
	el := float64(a.Elevation)
	if math.IsNaN(az) || math.IsInf(az, 0) {
		az = float64(DefaultAzimuth)
	}
	if math.IsNaN(el) || math.IsInf(el, 0) {
		el = float64(DefaultElevation)
	}
	az = math.Mod(az, 360)
	if az > 180 {
		az -= 360
	} else if az <= -180 {
		az += 360
	}
	if az == 0 {
		az = 0 // avoid -0
	}
	el = clamp64(el, -float64(MaxElevation), float64(MaxElevation))
	return Angle{
		Azimuth:   float32(az),
		Elevation: float32(el),
	}
}

// OrbitCamera is a right-handed (Y-up) orbit camera looking at Target from
// Distance away at Azimuth and Elevation degrees.
type OrbitCamera struct {
	Target       [3]float32
	Azimuth      float32
	Elevation    float32
	Distance     float32
	FOV          float32
	Near         float32
	Far          float32
	Orthographic bool
}

// DefaultCamera returns a perspective orbit camera framed on the world origin.
func DefaultCamera() OrbitCamera {
	return OrbitCamera{
		Target:    [3]float32{0, 0, 0},
		Azimuth:   DefaultAzimuth,
		Elevation: DefaultElevation,
		Distance:  4,
		FOV:       DefaultFOV,
		Near:      0.01,
		Far:       500,
	}
}

// FrameBounds returns a perspective orbit camera at angle that frames bounds cleanly.
func FrameBounds(bounds kiln.AABB, angle Angle) OrbitCamera {
	cam := DefaultCamera()
	a := angle.Normalized()
	cam.Azimuth = a.Azimuth
	cam.Elevation = a.Elevation

	c := bounds.Center()
	sz := bounds.Size()
	if !isFinite32(c.X) || !isFinite32(c.Y) || !isFinite32(c.Z) ||
		!isFinite32(sz.X) || !isFinite32(sz.Y) || !isFinite32(sz.Z) {
		return cam
	}
	radius := 0.5 * math.Sqrt(float64(sz.X)*float64(sz.X)+float64(sz.Y)*float64(sz.Y)+float64(sz.Z)*float64(sz.Z))
	if radius < 1e-4 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		radius = 0.5
	}
	fovRad := float64(cam.FOV) * math.Pi / 180.0
	dist := (radius / math.Sin(fovRad*0.5)) * 1.15
	if dist < float64(MinDistance) {
		dist = float64(MinDistance)
	}
	if dist > float64(MaxDistance) {
		dist = float64(MaxDistance)
	}

	cam.Target = [3]float32{c.X, c.Y, c.Z}
	cam.Distance = float32(dist)
	cam.Near = float32(dist * 0.002)
	cam.Far = float32(math.Max(dist*50, math.Max(radius*100, 100)))
	return cam
}

// Angle returns the camera's normalized viewing angle in degrees.
func (c OrbitCamera) Angle() Angle {
	return (Angle{Azimuth: c.Azimuth, Elevation: c.Elevation}).Normalized()
}

func (c OrbitCamera) effectiveParams() (dist, fovRad, near, far float64) {
	dist = float64(c.Distance)
	if dist <= 0 || math.IsNaN(dist) || math.IsInf(dist, 0) {
		dist = 4
	}
	fovDeg := float64(c.FOV)
	if fovDeg <= 3 || fovDeg >= 175 || math.IsNaN(fovDeg) || math.IsInf(fovDeg, 0) {
		fovDeg = float64(DefaultFOV)
	}
	fovRad = fovDeg * math.Pi / 180.0
	near = float64(c.Near)
	if near <= 0 || math.IsNaN(near) || math.IsInf(near, 0) {
		near = dist * 0.002
	}
	if maxNear := dist * 0.1; near > maxNear {
		near = maxNear
	}
	far = float64(c.Far)
	if far <= near || math.IsNaN(far) || math.IsInf(far, 0) {
		far = math.Max(dist*50, near+100)
	}
	if minFar := dist * 10; far < minFar {
		far = minFar
	}
	return dist, fovRad, near, far
}

func (c OrbitCamera) yawRad64() float64 {
	y := float64(c.Azimuth)
	if math.IsNaN(y) || math.IsInf(y, 0) {
		return float64(DefaultAzimuth) * math.Pi / 180.0
	}
	return y * math.Pi / 180.0
}

func (c OrbitCamera) pitchRad64() float64 {
	p := float64(c.Elevation)
	if math.IsNaN(p) || math.IsInf(p, 0) {
		return 0
	}
	return clamp64(p*math.Pi/180.0, -math.Pi/2, math.Pi/2)
}

func (c OrbitCamera) eyeDistance64() float64 {
	dist, _, near, far := c.effectiveParams()
	if c.Orthographic {
		return (near + far) * 0.5
	}
	return dist
}

// OrthoHeight returns the visible world height at Target.
func (c OrbitCamera) OrthoHeight() float32 {
	dist, fovRad, _, _ := c.effectiveParams()
	return float32(2 * dist * math.Tan(fovRad*0.5))
}

// Eye returns the camera world-space position.
func (c OrbitCamera) Eye() [3]float32 {
	dist := c.eyeDistance64()
	pitch := c.pitchRad64()
	yaw := c.yawRad64()
	cosP := math.Cos(pitch)
	sinP := math.Sin(pitch)
	sinY, cosY := math.Sincos(yaw)
	return [3]float32{
		float32(float64(c.Target[0]) + dist*cosP*sinY),
		float32(float64(c.Target[1]) + dist*sinP),
		float32(float64(c.Target[2]) + dist*cosP*cosY),
	}
}

func (c OrbitCamera) basis64() (right, up, forward [3]float64) {
	pitch := c.pitchRad64()
	sinY, cosY := math.Sincos(c.yawRad64())
	sinP, cosP := math.Sincos(pitch)
	forward = [3]float64{-cosP * sinY, -sinP, -cosP * cosY}
	right = [3]float64{cosY, 0, -sinY}
	up = normalize64(cross64(right, forward))
	return right, up, forward
}

// SceneCamera converts c into a *kiln.Camera (*scene3d.Camera) for a viewport of size w by h.
func (c OrbitCamera) SceneCamera(w, h float32) *kiln.Camera {
	_, fovRad, near, far := c.effectiveParams()
	aspect := float32(1)
	if w > 0 && h > 0 {
		aspect = w / h
	}
	eye := c.Eye()
	pos := math3d.Vec3{X: eye[0], Y: eye[1], Z: eye[2]}
	var cam *scene3d.Camera
	if c.Orthographic {
		cam = scene3d.NewOrthographicCamera(pos, c.OrthoHeight(), aspect, float32(near), float32(far))
	} else {
		cam = scene3d.NewPerspectiveCamera(pos, float32(fovRad), aspect, float32(near), float32(far))
	}
	_, up64, _ := c.basis64()
	cam.LookAt(
		math3d.Vec3{X: c.Target[0], Y: c.Target[1], Z: c.Target[2]},
		math3d.Vec3{X: float32(up64[0]), Y: float32(up64[1]), Z: float32(up64[2])},
	)
	return cam
}

// Orbit rotates the camera around Target by dAzDeg and dElDeg degrees.
func (c *OrbitCamera) Orbit(dAzDeg, dElDeg float32) {
	if c == nil {
		return
	}
	if isFinite32(dAzDeg) {
		c.Azimuth += dAzDeg
	}
	if isFinite32(dElDeg) {
		c.Elevation += dElDeg
	}
	if c.Elevation > MaxElevation {
		c.Elevation = MaxElevation
	}
	if c.Elevation < -MaxElevation {
		c.Elevation = -MaxElevation
	}
}

// OrbitPixels rotates the camera from a pointer drag of (dx, dy) points.
func (c *OrbitCamera) OrbitPixels(dx, dy float32) {
	c.Orbit(-dx*orbitDegreesPerPoint, dy*orbitDegreesPerPoint)
}

// Pan translates Target by dx along camera right and dy along camera up in world units.
func (c *OrbitCamera) Pan(dx, dy float32) {
	if c == nil || !isFinite32(dx) || !isFinite32(dy) {
		return
	}
	right, up, _ := c.basis64()
	c.Target[0] += float32(right[0]*float64(dx) + up[0]*float64(dy))
	c.Target[1] += float32(right[1]*float64(dx) + up[1]*float64(dy))
	c.Target[2] += float32(right[2]*float64(dx) + up[2]*float64(dy))
}

// PanPixels translates Target to track a pointer drag of (dx, dy) points across a viewport of height h.
func (c *OrbitCamera) PanPixels(dx, dy, h float32) {
	if c == nil || h <= 0 || !isFinite32(h) {
		return
	}
	dist, fovRad, _, _ := c.effectiveParams()
	worldPerPoint := (2 * dist * math.Tan(fovRad*0.5)) / float64(h)
	c.Pan(float32(-float64(dx)*worldPerPoint), float32(float64(dy)*worldPerPoint))
}

// ZoomBy divides Distance by factor (factor > 1 zooms in, 0 < factor < 1 zooms out).
func (c *OrbitCamera) ZoomBy(factor float32) {
	if c == nil || !(factor > 0) || !isFinite32(factor) {
		return
	}
	if c.Distance <= 0 || !isFinite32(c.Distance) {
		c.Distance = 4
	}
	c.Distance /= factor
	if c.Distance < MinDistance {
		c.Distance = MinDistance
	}
	if c.Distance > MaxDistance {
		c.Distance = MaxDistance
	}
}

// ZoomWheel adjusts Distance smoothly from a scroll wheel deltaY (negative zooms in, positive zooms out).
func (c *OrbitCamera) ZoomWheel(deltaY float32) {
	if c == nil || !isFinite32(deltaY) || deltaY == 0 {
		return
	}
	factor := float32(math.Exp(-float64(deltaY) * wheelZoomRate))
	c.ZoomBy(factor)
}

func isFinite32(v float32) bool {
	f := float64(v)
	return !math.IsNaN(f) && !math.IsInf(f, 0)
}

func clamp64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func cross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func normalize64(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
