package scenecore6

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ValidView reports whether name is a supported viewpoint preset.
func ValidView(name string) bool {
	return slices.Contains(scenecore5.AllViews, name)
}

// TurntableDistance is how far from the centre of bounds a TurntableCameraAt camera stands so that the model fits each of frames evenly spaced azimuths, times margin. Without box it fits the bounding sphere, as TurntableCamera does; with box it fits the eight corners of bounds as seen from each azimuth, which frames a tall, flat or long model much tighter. Either way the distance follows the field of view, so a narrower one flattens the perspective without changing the model's size on screen.
func TurntableDistance(bounds math3d.AABB, elevRad, fovDeg, aspect, margin float32, box bool, frames int) float32 {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	fovY := math3d.DegToRad(fovDeg)
	if !box {
		return scenecore4.FramingDistance(scenecore5.FrameRadius(bounds.Size()), fovY, aspect, margin)
	}
	tanV := math.Tan(float64(fovY) * 0.5)
	tanH := tanV * float64(aspect)
	center := bounds.Center()
	dist := float64(scenecore4.MinFrameRadius)
	for i := range max(frames, 1) {
		dir := scenecore4.TurntableDir(float32(2*math.Pi*float64(i))/float32(max(frames, 1)), elevRad)
		right := dir.Scale(-1).Cross(math3d.Vec3{Y: 1}).Norm()
		up := right.Cross(dir.Scale(-1))
		for _, c := range scenecore4.BoxCorners(bounds) {
			c = c.Sub(center)
			// A corner fits when its offset across the view is within the half field of view at its depth, dist minus its offset toward the camera.
			x, y, z := math.Abs(float64(c.Dot(right))), math.Abs(float64(c.Dot(up))), float64(c.Dot(dir))
			dist = max(dist, x/tanH+z, y/tanV+z)
		}
	}
	return float32(dist * float64(margin))
}

// TurntableCameraAt is TurntableCamera standing dist from the centre of bounds, such as TurntableDistance gives.
func TurntableCameraAt(bounds math3d.AABB, angleRad, elevRad, fovDeg, aspect, dist float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	center := bounds.Center()
	radius := scenecore5.FrameRadius(bounds.Size())
	cam := scene3d.NewPerspectiveCamera(center.Add(scenecore4.TurntableDir(angleRad, elevRad).Scale(dist)), math3d.DegToRad(fovDeg), aspect, scenecore4.NearPlane(dist), dist+radius*4+20)
	cam.LookAt(center, math3d.Vec3{Y: 1})
	return cam
}

func PerspectiveFramingCamera(bounds math3d.AABB, dir, up math3d.Vec3, fovDeg, aspect, margin float32) *scene3d.Camera {
	center := bounds.Center()
	size := bounds.Size()
	radius := scenecore5.FrameRadius(size)
	fovY := math3d.DegToRad(fovDeg)
	dist := scenecore4.FramingDistance(radius, fovY, aspect, margin)
	pos := center.Add(dir.Scale(dist))
	near := scenecore4.NearPlane(dist)
	far := dist + radius*4 + 20
	cam := scene3d.NewPerspectiveCamera(pos, fovY, aspect, near, far)
	cam.LookAt(center, up)
	return cam
}

// OrbitCameraAround is OrbitCamera circling center instead of the centre of bounds. When dist <= 0 it stands back far enough to frame the sphere around bounds, grown by center's distance from the bounds centre so the whole of bounds stays in view.
func OrbitCameraAround(center math3d.Vec3, bounds math3d.AABB, azDeg, elDeg, dist, fovDeg, aspect float32) *scene3d.Camera {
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
	fovY := math3d.DegToRad(fovDeg)
	radius := scenecore5.FrameRadius(bounds.Size()) + center.Sub(bounds.Center()).Len()
	if dist <= 0 {
		dist = scenecore4.FramingDistance(radius, fovY, aspect, 1.15)
	}
	pos := center.Add(dir.Scale(dist))
	far := max(dist+radius*4+20, dist*4+50)
	cam := scene3d.NewPerspectiveCamera(pos, fovY, aspect, scenecore4.NearPlane(dist), far)
	cam.LookAt(center, up)
	return cam
}

// OrbitOrthoCamera builds an orthographic camera orbiting bounds at spherical azimuth azDeg and elevation elDeg using a constant bounding-sphere ortho height so sprite scale stays identical across all directions.
func OrbitOrthoCamera(bounds math3d.AABB, azDeg, elDeg, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 1
	}
	azRad := math3d.DegToRad(azDeg)
	elRad := math3d.DegToRad(elDeg)
	cosE := float32(math.Cos(float64(elRad)))
	sinE := float32(math.Sin(float64(elRad)))
	sinA := float32(math.Sin(float64(azRad)))
	cosA := float32(math.Cos(float64(azRad)))
	dir := math3d.Vec3{X: cosE * sinA, Y: sinE, Z: cosE * cosA}.Norm()
	up := scenecore4.SafeUp(dir)

	center := bounds.Center()
	radius := scenecore5.FrameRadius(bounds.Size())
	dist := radius*2.5 + 1.0
	pos := center.Add(dir.Scale(dist))
	// Constant sphere-based ortho height so rotating azimuth never changes sprite pixel scale.
	orthoH := radius * 2.15
	if aspect < 1 {
		orthoH /= aspect
	}
	cam := scene3d.NewOrthographicCamera(pos, orthoH, aspect, 0.05, radius*6+20)
	cam.LookAt(center, up)
	return cam
}
