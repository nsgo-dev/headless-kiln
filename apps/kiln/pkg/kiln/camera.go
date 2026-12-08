package kiln

import (
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Camera, Vec3, and AABB re-export NSGo Game's 3D camera and geometry types so callers can drive cameras programmatically without extra conversions.
type (
	Camera = scene3d.Camera
	Vec3   = math3d.Vec3
	AABB   = math3d.AABB
)

// Standard viewpoint preset names accepted by ViewCamera.
const (
	ViewFront  = scene.ViewFront
	ViewBack   = scene.ViewBack
	ViewRight  = scene.ViewRight
	ViewLeft   = scene.ViewLeft
	ViewTop    = scene.ViewTop
	ViewBottom = scene.ViewBottom
	ViewIso    = scene.ViewIso
)

// AllViews returns every valid standard viewpoint preset name.
func AllViews() []string {
	return slices.Clone(scene.AllViews)
}

// DefaultViews returns the 6-angle turnaround sheet viewpoint order.
func DefaultViews() []string {
	return slices.Clone(scene.DefaultViews)
}

// ValidView reports whether name is a supported standard viewpoint preset.
func ValidView(name string) bool {
	return scene.ValidView(name)
}

// ViewCamera builds a camera framing bounds from the named viewpoint preset ("front", "back", "right", "left", "top", "bottom", or "iso") at the given aspect ratio.
func ViewCamera(bounds AABB, view string, aspect float32) (*Camera, error) {
	return scene.ViewCamera(bounds, view, aspect)
}

// FrameCameraOn repositions (and resizes OrthoHeight if orthographic) a copy of cam to tightly frame bounds while keeping cam's viewing direction and projection kind.
func FrameCameraOn(cam *Camera, bounds AABB, aspect float32) *Camera {
	return scene.FrameCameraOn(cam, bounds, aspect)
}

// OrbitCamera builds a perspective camera orbiting bounds at spherical azimuth azDeg (0 = +Z front, 90 = +X right) and elevation elDeg (-89..89).
// When dist > 0, that exact orbit radius in metres is used; otherwise the camera auto-frames bounds.
func OrbitCamera(bounds AABB, azDeg, elDeg, dist, fovDeg, aspect float32) *Camera {
	return scene.OrbitCamera(bounds, azDeg, elDeg, dist, fovDeg, aspect)
}

// OrbitOrthoCamera builds an orthographic camera orbiting bounds at spherical azimuth azDeg and elevation elDeg using a constant bounding-sphere ortho height so scale stays identical across directions.
func OrbitOrthoCamera(bounds AABB, azDeg, elDeg, aspect float32) *Camera {
	return scene.OrbitOrthoCamera(bounds, azDeg, elDeg, aspect)
}

// TurntableCamera builds a perspective camera orbiting bounds at azimuth angleRad (0 = +Z front) and elevation elevRad.
func TurntableCamera(bounds AABB, angleRad, elevRad, fovDeg, aspect float32) *Camera {
	return scene.TurntableCamera(bounds, angleRad, elevRad, fovDeg, aspect)
}

// FreeCamera builds a perspective camera at pos aimed at target.
func FreeCamera(pos, target Vec3, fovDeg, aspect float32) *Camera {
	return scene.FreeCamera(pos, target, fovDeg, aspect)
}

// AimCameraAt returns a copy of cam re-aimed at target while keeping its position and projection.
func AimCameraAt(cam *Camera, target Vec3) *Camera {
	return scene.AimCameraAt(cam, target)
}

// ApplyFocalLength returns a copy of cam whose vertical FOV matches a 35mm full-frame focal length in millimetres (no-op for orthographic cameras or non-positive mm).
func ApplyFocalLength(cam *Camera, mm float64) *Camera {
	return scene.ApplyFocalLength(cam, mm)
}

// FocalLengthToFOVDeg converts a 35mm full-frame focal length in millimetres (24 mm vertical sensor height) to vertical field of view in degrees.
func FocalLengthToFOVDeg(mm float64) float32 {
	return scene.FocalLengthToFOVDeg(mm)
}
