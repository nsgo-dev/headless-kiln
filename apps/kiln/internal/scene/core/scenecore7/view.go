package scenecore7

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// VisitPositions calls fn with the world position at the current pose of every vertex of objectID's visible drawables (all visible drawables when objectID is empty), skinned parts through their joints, in drawable, part and vertex order. It returns an error only when objectID does not exist in b.
func VisitPositions(b *scenemodel.Built, objectID string, fn func(math3d.Vec3)) error {
	return VisitPosed(b, objectID, nil, fn)
}

// VisitPosed is VisitPositions for the pose posed was measured in, which must be b's present one.
func VisitPosed(b *scenemodel.Built, objectID string, posed scenecore6.PosedParts, fn func(math3d.Vec3)) error {
	if b == nil {
		return nil
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return fmt.Errorf("unknown object id %q", objectID)
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || (root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root)) {
			continue
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			for _, wp := range posed.Of(d, pi, &jm) {
				fn(wp)
			}
		}
	}
	return nil
}

// drawableWorldBounds returns the world bounds of d's vertices at the current pose, skinned parts through their joints (see partWorldPositions).
func DrawableWorldBounds(d *scenemodel.Drawable) (math3d.AABB, bool) {
	return DrawablePosedBounds(d, nil)
}

// DrawablePosedBounds is DrawableWorldBounds for the pose posed was measured in, which must be d's present one.
func DrawablePosedBounds(d *scenemodel.Drawable, posed scenecore6.PosedParts) (math3d.AABB, bool) {
	var box math3d.AABB
	have := false
	var jm []math3d.Mat4
	for pi := range d.Parts {
		for _, wp := range posed.Of(d, pi, &jm) {
			if !have {
				box = math3d.AABB{Min: wp, Max: wp}
				have = true
			} else {
				box = box.ExpandPoint(wp)
			}
		}
	}
	return box, have
}

// ViewCamera builds a camera framing bounds from the named viewpoint preset ("front", "back", "right", "left", "top", "bottom", "iso", "isometric" or "dimetric") at the given aspect ratio.
func ViewCamera(bounds math3d.AABB, view string, aspect float32) (*scene3d.Camera, error) {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	center := bounds.Center()
	size := bounds.Size()
	radius := scenecore5.FrameRadius(size)

	dir, up, ortho, err := scenecore5.ViewBasis(view)
	if err != nil {
		return nil, err
	}

	if ortho {
		dist := radius*2.5 + 1.0
		pos := center.Add(dir.Scale(dist))
		cam := scene3d.NewOrthographicCamera(pos, 2, aspect, 0.05, radius*6+20)
		cam.LookAt(center, up)
		cam.Projection.OrthoHeight = scenecore5.FramedOrthoHeight(bounds, cam.Right(), cam.Up(), aspect, 1.15)
		return cam, nil
	}
	return scenecore6.PerspectiveFramingCamera(bounds, dir, up, 40, aspect, 1.15), nil
}

// TurntableCamera builds a perspective camera orbiting bounds at azimuth angleRad (0 = +Z front) and elevation elevRad.
func TurntableCamera(bounds math3d.AABB, angleRad, elevRad, fovDeg, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	return scenecore6.PerspectiveFramingCamera(bounds, scenecore4.TurntableDir(angleRad, elevRad), math3d.Vec3{Y: 1}, fovDeg, aspect, scenecore4.TurntableMargin)
}

// OrbitCamera builds a perspective camera orbiting bounds at spherical azimuth azDeg (0 = +Z front, 90 = +X right) and elevation elDeg (-89..89).
// When dist > 0, that exact orbit radius in metres is used; otherwise the camera auto-frames bounds.
func OrbitCamera(bounds math3d.AABB, azDeg, elDeg, dist, fovDeg, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	azRad := math3d.DegToRad(azDeg)
	elRad := math3d.DegToRad(elDeg)
	cosE := float32(math.Cos(float64(elRad)))
	sinE := float32(math.Sin(float64(elRad)))
	sinA := float32(math.Sin(float64(azRad)))
	cosA := float32(math.Cos(float64(azRad)))
	dir := math3d.Vec3{X: cosE * sinA, Y: sinE, Z: cosE * cosA}.Norm()
	up := scenecore4.SafeUp(dir)
	if dist <= 0 {
		return scenecore6.PerspectiveFramingCamera(bounds, dir, up, fovDeg, aspect, 1.15)
	}
	center := bounds.Center()
	radius := scenecore5.FrameRadius(bounds.Size())
	pos := center.Add(dir.Scale(dist))
	near := scenecore4.NearPlane(dist)
	far := max(dist+radius*4+20, dist*4+50)
	cam := scene3d.NewPerspectiveCamera(pos, math3d.DegToRad(fovDeg), aspect, near, far)
	cam.LookAt(center, up)
	return cam
}
