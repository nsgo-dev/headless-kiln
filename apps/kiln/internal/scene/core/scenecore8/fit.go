package scenecore8

import (
	"math"
	"slices"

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

// StageMargin is FitMargin for a model with bounds on the paper of a studio, which has air around it: it fills 84 % of its frame, and something tall and narrow, which has air enough at its sides, 89 %.
func StageMargin(bounds math3d.AABB) float32 { return 1.19 - 0.065*upright(bounds) }

// upright is 0 for a model about as wide as it is high or wider, and 1 for one that stands like a figure.
func upright(bounds math3d.AABB) float32 {
	size := bounds.Size()
	u := min(max(size.Y/max(size.X, size.Z, 1e-6)-1.1, 0)/0.6, 1)
	return u * u * (3 - 2*u)
}

// FitCameraOn is cam moved so that objectID's vertices as posed now, or the whole model's without one, fill the frame but for FitMargin; bounds is what TargetBounds gives for it. Points and lines have no vertices to visit, so a model that reaches farther than its meshes is fitted by the corners of bounds.
func FitCameraOn(b *scenemodel.Built, objectID string, bounds math3d.AABB, cam *scene3d.Camera, aspect float32) *scene3d.Camera {
	return FitCameraWithin(b, objectID, bounds, cam, aspect, FitMargin)
}

// FitCameraWithin is FitCameraOn with margin in place of FitMargin.
func FitCameraWithin(b *scenemodel.Built, objectID string, bounds math3d.AABB, cam *scene3d.Camera, aspect, margin float32) *scene3d.Camera {
	var drawn math3d.AABB
	have := false
	fitted := scenecore6.FitCamera(cam, aspect, margin, func(fn func(math3d.Vec3)) {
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
	return scenecore6.FitCamera(cam, aspect, margin, func(fn func(math3d.Vec3)) {
		for _, c := range scenecore4.BoxCorners(bounds) {
			fn(c)
		}
	})
}

// The upright turn FittedTurnCamera fits is looked at in this many bands of height and from this many sides.
const (
	turnBands = 256
	turnSides = 48
)

// FittedTurnCamera is the first camera of a turntable: at azimuth 0 and elevRad above the horizon, as near as objectID, or the subject whose bounds are given, lets it stand for the whole of it to stay in the frame while it turns about the upright axis through the centre of bounds, but for margin. It looks at that axis, at the height that centres what the turn sweeps. TurnCamera gives the others.
func FittedTurnCamera(b *scenemodel.Built, objectID string, bounds math3d.AABB, elevRad, fovDeg, aspect, margin float32) *scene3d.Camera {
	center, size := bounds.Center(), bounds.Size()
	// A band keeps its point farthest from the axis, which sweeps the widest circle.
	type ring struct{ r, y float32 }
	rings := make([]ring, turnBands)
	for i := range rings {
		rings[i].r = -1
	}
	slack := math3d.Vec3One().Scale(1e-4 * size.Len())
	inside := math3d.AABB{Min: bounds.Min.Sub(slack), Max: bounds.Max.Add(slack)}
	_ = scenecore7.VisitPositions(b, objectID, func(p math3d.Vec3) {
		if !inside.Contains(p) {
			// A floor or backdrop beside the subject.
			return
		}
		i := 0
		if size.Y > 0 {
			i = min(max(int((p.Y-bounds.Min.Y)/size.Y*turnBands), 0), turnBands-1)
		}
		if r := float32(math.Hypot(float64(p.X-center.X), float64(p.Z-center.Z))); r > rings[i].r {
			rings[i] = ring{r, p.Y}
		}
	})
	rings = slices.DeleteFunc(rings, func(r ring) bool { return r.r < 0 })
	if len(rings) == 0 {
		// Points and lines have no vertices to visit.
		r := float32(math.Hypot(float64(size.X), float64(size.Z)) / 2)
		rings = []ring{{r, bounds.Min.Y}, {r, bounds.Max.Y}}
	} else {
		// The ends lie nearer the axis than the widest points of their bands, but higher and lower.
		rings = append(rings, ring{0, bounds.Min.Y}, ring{0, bounds.Max.Y})
	}
	// The corners of each ring's polygon lie so far out that its sides touch the circle.
	out := 1 / math.Cos(math.Pi/turnSides)
	cam := scenecore6.TurntableCameraAt(bounds, 0, elevRad, fovDeg, aspect, max(size.Len(), scenecore4.MinFrameRadius))
	first := *scenecore6.FitCamera(cam, aspect, margin, func(fn func(math3d.Vec3)) {
		for _, r := range rings {
			for i := range turnSides {
				s, c := math.Sincos(2 * math.Pi * float64(i) / turnSides)
				fn(math3d.Vec3{X: center.X + r.r*float32(out*s), Y: r.y, Z: center.Z + r.r*float32(out*c)})
			}
		}
	})
	first.Pos.X = center.X
	return &first
}

// TurnCamera is cam swung by angle radians about the upright axis through center.
func TurnCamera(cam *scene3d.Camera, center math3d.Vec3, angle float32) *scene3d.Camera {
	out := *cam
	q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, angle)
	out.Pos, out.Rot = center.Add(q.RotateVec3(cam.Pos.Sub(center))), q.Mul(cam.Rot)
	return &out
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

// ModelCamera is the camera a model file without one is shown through: at three quarters from the front with a long lens, from above for something low or wide, and for something upright, such as a figure, from a little under the height of its eyes, where it meets the viewer.
func ModelCamera(bounds math3d.AABB, aspect float32) *scene3d.Camera {
	u := upright(bounds)
	return scenecore7.OrbitCamera(bounds, 32, 20-13*u, 0, 30-6*u, aspect)
}
