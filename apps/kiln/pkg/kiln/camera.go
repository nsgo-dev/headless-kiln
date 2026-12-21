package kiln

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// Camera, Vec3, and AABB re-export NSGo Game's 3D camera and geometry types so callers can drive cameras programmatically without extra conversions.
type (
	Camera = scene3d.Camera
	Vec3   = math3d.Vec3
	AABB   = math3d.AABB
)

// Standard viewpoint preset names accepted by ViewCamera.
const (
	ViewFront  = scenecore4.ViewFront
	ViewBack   = scenecore4.ViewBack
	ViewRight  = scenecore4.ViewRight
	ViewLeft   = scenecore4.ViewLeft
	ViewTop    = scenecore4.ViewTop
	ViewBottom = scenecore4.ViewBottom
	ViewIso    = scenecore4.ViewIso
	// ViewIsometric is a true isometric orthographic view, 45 degrees around and IsometricElevation down.
	ViewIsometric = scenecore4.ViewIsometric
	// ViewDimetric is the 2:1 pixel-art dimetric orthographic view, 45 degrees around and DimetricElevation down.
	ViewDimetric = scenecore4.ViewDimetric
)

// Camera elevations in degrees of the isometric and dimetric presets, for SpriteOptions.Elevation and orbit cameras.
const (
	// IsometricElevation is atan(1/sqrt(2)), about 35.264 degrees: the three axes foreshorten equally.
	IsometricElevation = scenecore4.IsometricElevation
	// DimetricElevation is 30 degrees: ground axes 45 degrees around project with a 1:2 slope (26.565 degrees).
	DimetricElevation = scenecore4.DimetricElevation
)

// AllViews returns every valid standard viewpoint preset name.
func AllViews() []string {
	return slices.Clone(scenecore5.AllViews)
}

// DefaultViews returns the 6-angle turnaround sheet viewpoint order.
func DefaultViews() []string {
	return slices.Clone(scenecore5.DefaultViews)
}

// ValidView reports whether name is a supported standard viewpoint preset.
func ValidView(name string) bool {
	return scenecore6.ValidView(name)
}

// ViewCamera builds a camera framing bounds from the named viewpoint preset ("front", "back", "right", "left", "top", "bottom", "iso", "isometric" or "dimetric") at the given aspect ratio.
func ViewCamera(bounds AABB, view string, aspect float32) (*Camera, error) {
	return scenecore7.ViewCamera(bounds, view, aspect)
}

// FrameCameraOn repositions (and resizes OrthoHeight if orthographic) a copy of cam to tightly frame bounds while keeping cam's viewing direction and projection kind.
func FrameCameraOn(cam *Camera, bounds AABB, aspect float32) *Camera {
	return scenecore8.FrameCameraOn(cam, bounds, aspect)
}

// OrbitCamera builds a perspective camera orbiting bounds at spherical azimuth azDeg (0 = +Z front, 90 = +X right) and elevation elDeg (-89..89).
// When dist > 0, that exact orbit radius in metres is used; otherwise the camera auto-frames bounds.
func OrbitCamera(bounds AABB, azDeg, elDeg, dist, fovDeg, aspect float32) *Camera {
	return scenecore7.OrbitCamera(bounds, azDeg, elDeg, dist, fovDeg, aspect)
}

// OrbitOrthoCamera builds an orthographic camera orbiting bounds at spherical azimuth azDeg and elevation elDeg using a constant bounding-sphere ortho height so scale stays identical across directions.
func OrbitOrthoCamera(bounds AABB, azDeg, elDeg, aspect float32) *Camera {
	return scenecore6.OrbitOrthoCamera(bounds, azDeg, elDeg, aspect)
}

// TurntableCamera builds a perspective camera orbiting bounds at azimuth angleRad (0 = +Z front) and elevation elevRad.
func TurntableCamera(bounds AABB, angleRad, elevRad, fovDeg, aspect float32) *Camera {
	return scenecore7.TurntableCamera(bounds, angleRad, elevRad, fovDeg, aspect)
}

// FreeCamera builds a perspective camera at pos aimed at target.
func FreeCamera(pos, target Vec3, fovDeg, aspect float32) *Camera {
	return scenecore5.FreeCamera(pos, target, fovDeg, aspect)
}

// AimCameraAt returns a copy of cam re-aimed at target while keeping its position and projection.
func AimCameraAt(cam *Camera, target Vec3) *Camera {
	return scenecore5.AimCameraAt(cam, target)
}

// ApplyFocalLength returns a copy of cam whose vertical FOV matches a 35mm full-frame focal length in millimetres (no-op for orthographic cameras or non-positive mm).
func ApplyFocalLength(cam *Camera, mm float64) *Camera {
	return scenecore5.ApplyFocalLength(cam, mm)
}

// FocalLengthToFOVDeg converts a 35mm full-frame focal length in millimetres (24 mm vertical sensor height) to vertical field of view in degrees.
func FocalLengthToFOVDeg(mm float64) float32 {
	return scenecore4.FocalLengthToFOVDeg(mm)
}
