package scenecore5

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// AllViews lists every valid viewpoint preset name.
var AllViews = []string{scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom, scenecore4.ViewIso, scenecore4.ViewIsometric, scenecore4.ViewDimetric}

// DefaultViews is the 6-angle turnaround sheet order used by kiln views.
var DefaultViews = []string{scenecore4.ViewFront, scenecore4.ViewRight, scenecore4.ViewBack, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewIso}

// viewBasis is the named viewpoint's direction from the subject to the camera, its up vector, and whether it is orthographic: every preset but iso is.
func ViewBasis(view string) (dir, up math3d.Vec3, ortho bool, err error) {
	switch view {
	case scenecore4.ViewFront:
		return math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, true, nil
	case scenecore4.ViewBack:
		return math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}, true, nil
	case scenecore4.ViewRight:
		return math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, true, nil
	case scenecore4.ViewLeft:
		return math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}, true, nil
	case scenecore4.ViewTop:
		return math3d.Vec3{Y: 1}, math3d.Vec3{Z: -1}, true, nil
	case scenecore4.ViewBottom:
		return math3d.Vec3{Y: -1}, math3d.Vec3{Z: 1}, true, nil
	case scenecore4.ViewIso:
		return math3d.Vec3{X: 1, Y: 0.75, Z: 1}.Norm(), math3d.Vec3{Y: 1}, false, nil
	case scenecore4.ViewIsometric, scenecore4.ViewDimetric:
		elev, _ := scenecore4.ProjectionElevation(view)
		return scenecore4.TurntableDir(math3d.DegToRad(float32(scenecore4.ProjectionAzimuth)), math3d.DegToRad(float32(elev))), math3d.Vec3{Y: 1}, true, nil
	}
	return math3d.Vec3{}, math3d.Vec3{}, false, fmt.Errorf("unknown view %q (want front, back, right, left, top, bottom, iso, isometric or dimetric)", view)
}

// frameRadius is the radius of the sphere around a box of size that a framing camera keeps in view.
func FrameRadius(size math3d.Vec3) float32 {
	return max(size.Len()*0.5, scenecore4.MinFrameRadius)
}

func FramedOrthoHeight(bounds math3d.AABB, right, up math3d.Vec3, aspect, margin float32) float32 {
	corners := scenecore4.BoxCorners(bounds)
	minR, maxR := float32(math.Inf(1)), float32(math.Inf(-1))
	minU, maxU := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, c := range corners {
		pr := c.Dot(right)
		pu := c.Dot(up)
		minR, maxR = min(minR, pr), max(maxR, pr)
		minU, maxU = min(minU, pu), max(maxU, pu)
	}
	projW := max(maxR-minR, 2*scenecore4.MinFrameRadius)
	projH := max(maxU-minU, 2*scenecore4.MinFrameRadius)
	return max(projH, projW/aspect) * margin
}

// FreeCamera builds a perspective camera at pos aimed at target.
func FreeCamera(pos, target math3d.Vec3, fovDeg, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	delta := pos.Sub(target)
	dist := delta.Len()
	if dist < 1e-4 {
		delta = math3d.Vec3{Z: 1}
		dist = 1
	}
	dir := delta.Scale(1 / dist)
	near := scenecore4.NearPlane(dist)
	far := max(dist*10+100, 500)
	cam := scene3d.NewPerspectiveCamera(pos, math3d.DegToRad(fovDeg), aspect, near, far)
	cam.LookAt(target, scenecore4.SafeUp(dir))
	return cam
}

// AimCameraAt returns a copy of cam re-aimed at target while keeping its position and projection.
func AimCameraAt(cam *scene3d.Camera, target math3d.Vec3) *scene3d.Camera {
	if cam == nil {
		return nil
	}
	cp := *cam
	delta := cp.Pos.Sub(target)
	if delta.LenSq() > 1e-8 {
		cp.LookAt(target, scenecore4.SafeUp(delta.Norm()))
	}
	return &cp
}

// ApplyFocalLength returns a copy of cam whose vertical FOV matches a 35mm full-frame focal length in millimetres (no-op for orthographic cameras or non-positive mm).
func ApplyFocalLength(cam *scene3d.Camera, mm float64) *scene3d.Camera {
	if cam == nil || mm <= 0 {
		return cam
	}
	cp := *cam
	if cp.Projection.Kind == scene3d.ProjectionPerspective {
		cp.Projection.FOVY = math3d.DegToRad(scenecore4.FocalLengthToFOVDeg(mm))
	}
	return &cp
}
