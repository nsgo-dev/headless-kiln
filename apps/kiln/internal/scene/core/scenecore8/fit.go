package scenecore8

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FitMargin is the frame's side as a multiple of the model's in it: a view fitted to the model fills 87 % of its frame.
const FitMargin = 1.15

// FitCameraOn is cam moved so that objectID's vertices as posed now, or the whole model's without one, fill the frame but for FitMargin; bounds is what TargetBounds gives for it. Points and lines have no vertices to visit, so a model that reaches farther than its meshes is fitted by the corners of bounds.
func FitCameraOn(b *scenemodel.Built, objectID string, bounds math3d.AABB, cam *scene3d.Camera, aspect float32) *scene3d.Camera {
	var drawn math3d.AABB
	have := false
	fitted := scenecore6.FitCamera(cam, aspect, FitMargin, func(fn func(math3d.Vec3)) {
		_ = scenecore7.VisitPositions(b, objectID, func(p math3d.Vec3) {
			if !have {
				drawn, have = math3d.AABB{Min: p, Max: p}, true
			} else {
				drawn = drawn.ExpandPoint(p)
			}
			fn(p)
		})
	})
	if have && drawn == bounds {
		return fitted
	}
	return scenecore6.FitCamera(cam, aspect, FitMargin, func(fn func(math3d.Vec3)) {
		for _, c := range scenecore4.BoxCorners(bounds) {
			fn(c)
		}
	})
}

// FittedViewCamera is ViewCamera, which knows only bounds, with the views from an angle fitted to the model itself (see FitCameraOn).
func FittedViewCamera(b *scenemodel.Built, objectID string, bounds math3d.AABB, view string, aspect float32) (*scene3d.Camera, error) {
	cam, err := scenecore7.ViewCamera(bounds, view, aspect)
	if err != nil {
		return nil, err
	}
	if dir, _, _, err := scenecore5.ViewBasis(view); err != nil || max(dir.X, dir.Y, dir.Z, -dir.X, -dir.Y, -dir.Z) > 0.999 {
		return cam, err
	}
	return FitCameraOn(b, objectID, bounds, cam, aspect), nil
}

// FittedOrbitCamera is OrbitCamera at the distance that fits the model itself (see FitCameraOn).
func FittedOrbitCamera(b *scenemodel.Built, objectID string, bounds math3d.AABB, azDeg, elDeg, fovDeg, aspect float32) *scene3d.Camera {
	return FitCameraOn(b, objectID, bounds, scenecore7.OrbitCamera(bounds, azDeg, elDeg, 0, fovDeg, aspect), aspect)
}
