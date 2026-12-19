package camera

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

const (
	// DefaultFOV is the default vertical field of view in radians (40 degrees, matching Kiln).
	DefaultFOV float32 = float32(40.0 * math.Pi / 180.0)
	// DefaultYaw is the default 3/4 horizontal orbit angle in radians.
	DefaultYaw float32 = 0.65
	// DefaultPitch is the default 3/4 vertical elevation angle in radians.
	DefaultPitch float32 = 0.42
	// MaxPitch limits orbit pitch slightly short of straight up/down to prevent flipping.
	MaxPitch float32 = float32(math.Pi/2) - 0.01
	// MinDistance is the closest allowed orbit distance, far enough below a millimetre part's framing distance that framing and zoom scale with the asset.
	MinDistance float32 = 1e-4
	// MaxDistance is the farthest allowed orbit distance.
	MaxDistance float32 = 50000

	orbitRadiansPerPoint float32 = 0.0075
	wheelZoomRate        float64 = 0.0025
)

// Preset identifies a standard inspection viewpoint.
type Preset uint8

const (
	PresetFront Preset = iota + 1
	PresetBack
	PresetLeft
	PresetRight
	PresetTop
	PresetThreeQuarter
	PresetBottom
)

// AllPresets lists the 7 standard inspection presets in keyboard shortcut order (1-7).
var AllPresets = []Preset{
	PresetFront,
	PresetBack,
	PresetLeft,
	PresetRight,
	PresetTop,
	PresetThreeQuarter,
	PresetBottom,
}

// Label returns the concise button label for p.
func (p Preset) Label() string {
	switch p {
	case PresetFront:
		return "Front"
	case PresetBack:
		return "Back"
	case PresetLeft:
		return "Left"
	case PresetRight:
		return "Right"
	case PresetTop:
		return "Top"
	case PresetThreeQuarter:
		return "3/4"
	case PresetBottom:
		return "Bottom"
	default:
		return ""
	}
}

// Key returns the keyboard shortcut digit ("1"-"7") for p.
func (p Preset) Key() string {
	switch p {
	case PresetFront:
		return "1"
	case PresetBack:
		return "2"
	case PresetLeft:
		return "3"
	case PresetRight:
		return "4"
	case PresetTop:
		return "5"
	case PresetThreeQuarter:
		return "6"
	case PresetBottom:
		return "7"
	default:
		return ""
	}
}

// Angles returns the (yaw, pitch) in radians for p.
func (p Preset) Angles() (yaw, pitch float32) {
	switch p {
	case PresetFront:
		return 0, 0
	case PresetBack:
		return float32(math.Pi), 0
	case PresetLeft:
		return float32(-math.Pi / 2), 0
	case PresetRight:
		return float32(math.Pi / 2), 0
	case PresetTop:
		return 0, float32(math.Pi / 2)
	case PresetBottom:
		return 0, float32(-math.Pi / 2)
	case PresetThreeQuarter:
		return DefaultYaw, DefaultPitch
	default:
		return DefaultYaw, DefaultPitch
	}
}

// ApplyPreset snaps c to the viewpoint p framed around home's target and distance,
// while preserving c's current Orthographic projection mode.
func (c *OrbitCamera) ApplyPreset(p Preset, home OrbitCamera) {
	if c == nil {
		return
	}
	ortho := c.Orthographic
	*c = home
	c.Yaw, c.Pitch = p.Angles()
	c.Orthographic = ortho
}

// ToggleOrthographic switches between perspective and orthographic projection
// and returns the new orthographic state.
func (c *OrbitCamera) ToggleOrthographic() bool {
	if c == nil {
		return false
	}
	c.Orthographic = !c.Orthographic
	return c.Orthographic
}

// OrbitCamera is a right-handed (Y-up) orbit camera looking at Target from
// Distance away at azimuth Yaw and elevation Pitch.
type OrbitCamera struct {
	Target       [3]float32
	Yaw          float32
	Pitch        float32
	Distance     float32
	FOV          float32
	Near         float32
	Far          float32
	Orthographic bool
}

// Default returns a perspective orbit camera framed on the world origin.
func Default() OrbitCamera {
	return OrbitCamera{
		Target:   [3]float32{0, 0, 0},
		Yaw:      DefaultYaw,
		Pitch:    DefaultPitch,
		Distance: 4,
		FOV:      DefaultFOV,
		Near:     0.01,
		Far:      500,
	}
}

// FrameBounds returns a 3/4 perspective orbit camera that frames bounds cleanly.
func FrameBounds(bounds math3d.AABB) OrbitCamera {
	cam := Default()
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
	halfFOV := float64(cam.FOV) * 0.5
	dist := (radius / math.Sin(halfFOV)) * 1.15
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

func (c OrbitCamera) effectiveParams() (dist, fov, near, far float64) {
	dist = float64(c.Distance)
	if dist <= 0 || math.IsNaN(dist) || math.IsInf(dist, 0) {
		dist = 4
	}
	fov = float64(c.FOV)
	if fov <= 0.05 || fov >= math.Pi-0.05 || math.IsNaN(fov) || math.IsInf(fov, 0) {
		fov = float64(DefaultFOV)
	}
	near = float64(c.Near)
	if near <= 0 || math.IsNaN(near) || math.IsInf(near, 0) {
		near = dist * 0.002
	}
	// Ensure near plane stays safely in front of Target when zoomed in closely.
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
	return dist, fov, near, far
}

func (c OrbitCamera) pitch64() float64 {
	p := float64(c.Pitch)
	if math.IsNaN(p) || math.IsInf(p, 0) {
		return 0
	}
	return clamp64(p, -math.Pi/2, math.Pi/2)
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
	dist, fov, _, _ := c.effectiveParams()
	return float32(2 * dist * math.Tan(fov*0.5))
}

// Eye returns the camera world-space position.
func (c OrbitCamera) Eye() [3]float32 {
	dist := c.eyeDistance64()
	pitch := c.pitch64()
	yaw := float64(c.Yaw)
	cosP := math.Cos(pitch)
	sinP := math.Sin(pitch)
	sinY, cosY := math.Sincos(yaw)
	return [3]float32{
		float32(float64(c.Target[0]) + dist*cosP*sinY),
		float32(float64(c.Target[1]) + dist*sinP),
		float32(float64(c.Target[2]) + dist*cosP*cosY),
	}
}

// Basis returns orthonormal right, up, and forward (eye-to-target) unit vectors in world space.
func (c OrbitCamera) Basis() (right, up, forward [3]float32) {
	r, u, f := c.basis64()
	return vec32(r), vec32(u), vec32(f)
}

func (c OrbitCamera) basis64() (right, up, forward [3]float64) {
	pitch := c.pitch64()
	sinY, cosY := math.Sincos(float64(c.Yaw))
	sinP, cosP := math.Sincos(pitch)
	forward = [3]float64{-cosP * sinY, -sinP, -cosP * cosY}
	right = [3]float64{cosY, 0, -sinY}
	up = normalize64(cross64(right, forward))
	return right, up, forward
}

// SceneCamera converts c into a *scene3d.Camera for a viewport of size w by h.
func (c OrbitCamera) SceneCamera(w, h float32) *scene3d.Camera {
	_, fov, near, far := c.effectiveParams()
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
		cam = scene3d.NewPerspectiveCamera(pos, float32(fov), aspect, float32(near), float32(far))
	}
	_, up, _ := c.Basis()
	cam.LookAt(
		math3d.Vec3{X: c.Target[0], Y: c.Target[1], Z: c.Target[2]},
		math3d.Vec3{X: up[0], Y: up[1], Z: up[2]},
	)
	return cam
}

// Orbit rotates the camera around Target by dyaw and dpitch radians.
func (c *OrbitCamera) Orbit(dyaw, dpitch float32) {
	if c == nil {
		return
	}
	if isFinite32(dyaw) {
		c.Yaw += dyaw
	}
	if isFinite32(dpitch) {
		c.Pitch += dpitch
	}
	if c.Pitch > MaxPitch {
		c.Pitch = MaxPitch
	}
	if c.Pitch < -MaxPitch {
		c.Pitch = -MaxPitch
	}
}

// OrbitPixels rotates the camera from a pointer drag of (dx, dy) points.
func (c *OrbitCamera) OrbitPixels(dx, dy float32) {
	c.Orbit(-dx*orbitRadiansPerPoint, dy*orbitRadiansPerPoint)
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
	dist, fov, _, _ := c.effectiveParams()
	worldPerPoint := (2 * dist * math.Tan(fov*0.5)) / float64(h)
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

func vec32(v [3]float64) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}
