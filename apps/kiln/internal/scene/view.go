package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Standard Blender-style viewpoint presets accepted by -view and kiln views.
const (
	ViewFront  = "front"
	ViewBack   = "back"
	ViewRight  = "right"
	ViewLeft   = "left"
	ViewTop    = "top"
	ViewBottom = "bottom"
	ViewIso    = "iso"
)

// AllViews lists every valid viewpoint preset name.
var AllViews = []string{ViewFront, ViewBack, ViewRight, ViewLeft, ViewTop, ViewBottom, ViewIso}

// DefaultViews is the 6-angle turnaround sheet order used by kiln views.
var DefaultViews = []string{ViewFront, ViewRight, ViewBack, ViewLeft, ViewTop, ViewIso}

// ValidView reports whether name is a supported viewpoint preset.
func ValidView(name string) bool {
	return slices.Contains(AllViews, name)
}

// TargetBounds computes the world-space AABB of objectID (including all descendant drawables), or of all visible drawables in b when objectID is empty.
// Returns (bounds, found, err) where err is non-nil only when objectID does not exist in b.
func TargetBounds(b *scenemodel.Built, objectID string) (math3d.AABB, bool, error) {
	if b == nil {
		return math3d.AABB{}, false, nil
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return math3d.AABB{}, false, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	var box math3d.AABB
	have := false
	include := func(nb math3d.AABB) {
		if !have {
			box = nb
			have = true
		} else {
			box = box.Union(nb)
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !isDescendantOrSelf(d.Node, root) {
			continue
		}
		if lb, ok := drawableWorldBounds(d); ok {
			include(lb)
		}
	}
	if !have && root != nil {
		// Empty pivot with no drawables: frame a 1 m cube around its world position.
		p := root.WorldTransform().Pos
		half := math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
		return math3d.AABB{Min: p.Sub(half), Max: p.Add(half)}, true, nil
	}
	return box, have, nil
}

// SubjectBounds is TargetBounds for orbiting a whole scene: with objectID empty it leaves out every drawable whose world bounds are flat along an axis (at most FlatY thick), such as the floor kiln import lays under a model, a ground plane, a wall or a backdrop, so the stage does not set the framing. It falls back to TargetBounds when nothing else is visible or objectID names an object.
func SubjectBounds(b *scenemodel.Built, objectID string) (math3d.AABB, bool, error) {
	if b == nil || objectID != "" {
		return TargetBounds(b, objectID)
	}
	var box math3d.AABB
	have := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		lb, ok := drawableWorldBounds(d)
		if !ok {
			continue
		}
		if s := lb.Size(); min(s.X, s.Y, s.Z) <= FlatY {
			continue
		}
		if have {
			box = box.Union(lb)
		} else {
			box, have = lb, true
		}
	}
	if !have {
		return TargetBounds(b, "")
	}
	return box, true, nil
}

// VisitPositions calls fn with the world position at the current pose of every vertex of objectID's visible drawables (all visible drawables when objectID is empty), skinned parts through their joints, in drawable, part and vertex order. It returns an error only when objectID does not exist in b.
func VisitPositions(b *scenemodel.Built, objectID string, fn func(math3d.Vec3)) error {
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
	var jm []math3d.Mat4
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || (root != nil && !isDescendantOrSelf(d.Node, root)) {
			continue
		}
		for pi := range d.Parts {
			for _, wp := range partWorldPositions(d, pi, &jm) {
				fn(wp)
			}
		}
	}
	return nil
}

// PlaceOrthoCamera returns a copy of the orthographic camera cam, looking the same way, that draws pxPerMetre pixels per metre in a w x h-pixel image and puts the world point anchor at pixel (ax, ay), measured from the image's top-left corner. Its near and far planes stay where cam had them around anchor's depth.
func PlaceOrthoCamera(cam *scene3d.Camera, anchor math3d.Vec3, pxPerMetre float64, w, h int, ax, ay float64) *scene3d.Camera {
	cp := *cam
	right, up, fwd := cam.Right(), cam.Up(), cam.Forward()
	// The view centre sits in the plane through anchor facing the camera, shifted so anchor lands at (ax, ay).
	centre := anchor.Sub(right.Scale(float32((ax - float64(w)/2) / pxPerMetre))).Sub(up.Scale(float32((float64(h)/2 - ay) / pxPerMetre)))
	depth := anchor.Sub(cam.Pos).Dot(fwd)
	cp.Pos = centre.Sub(fwd.Scale(depth))
	cp.Projection.OrthoHeight = float32(float64(h) / pxPerMetre)
	return &cp
}

func nodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func isDescendantOrSelf(node, ancestor *scene3d.Node) bool {
	for cur := node; cur != nil; cur = cur.Parent() {
		if cur == ancestor {
			return true
		}
	}
	return false
}

// drawableWorldBounds returns the world bounds of d's vertices at the current pose, skinned parts through their joints (see partWorldPositions).
func drawableWorldBounds(d *scenemodel.Drawable) (math3d.AABB, bool) {
	var box math3d.AABB
	have := false
	var jm []math3d.Mat4
	for pi := range d.Parts {
		for _, wp := range partWorldPositions(d, pi, &jm) {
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

// ViewCamera builds a camera framing bounds from the named viewpoint preset ("front", "back", "right", "left", "top", "bottom", or "iso") at the given aspect ratio.
func ViewCamera(bounds math3d.AABB, view string, aspect float32) (*scene3d.Camera, error) {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	center := bounds.Center()
	size := bounds.Size()
	radius := frameRadius(size)

	dir, up, ortho, err := viewBasis(view)
	if err != nil {
		return nil, err
	}

	if ortho {
		dist := radius*2.5 + 1.0
		pos := center.Add(dir.Scale(dist))
		cam := scene3d.NewOrthographicCamera(pos, 2, aspect, 0.05, radius*6+20)
		cam.LookAt(center, up)
		cam.Projection.OrthoHeight = framedOrthoHeight(bounds, cam.Right(), cam.Up(), aspect, 1.15)
		return cam, nil
	}
	return perspectiveFramingCamera(bounds, dir, up, 40, aspect, 1.15), nil
}

// viewBasis is the named viewpoint's direction from the subject to the camera, its up vector, and whether it is orthographic: every preset but iso is.
func viewBasis(view string) (dir, up math3d.Vec3, ortho bool, err error) {
	switch view {
	case ViewFront:
		return math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}, true, nil
	case ViewBack:
		return math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}, true, nil
	case ViewRight:
		return math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, true, nil
	case ViewLeft:
		return math3d.Vec3{X: -1}, math3d.Vec3{Y: 1}, true, nil
	case ViewTop:
		return math3d.Vec3{Y: 1}, math3d.Vec3{Z: -1}, true, nil
	case ViewBottom:
		return math3d.Vec3{Y: -1}, math3d.Vec3{Z: 1}, true, nil
	case ViewIso:
		return math3d.Vec3{X: 1, Y: 0.75, Z: 1}.Norm(), math3d.Vec3{Y: 1}, false, nil
	}
	return math3d.Vec3{}, math3d.Vec3{}, false, fmt.Errorf("unknown view %q (want front, back, right, left, top, bottom or iso)", view)
}

// FrameCameraOn repositions (and resizes orthoHeight if orthographic) a copy of cam to tightly frame bounds while keeping cam's viewing direction and projection kind.
func FrameCameraOn(cam *scene3d.Camera, bounds math3d.AABB, aspect float32) *scene3d.Camera {
	if cam == nil {
		c, _ := ViewCamera(bounds, ViewIso, aspect)
		return c
	}
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	cp := *cam
	cp.Projection.Aspect = aspect
	center := bounds.Center()
	size := bounds.Size()
	radius := frameRadius(size)
	fwd := cp.Forward()
	if cp.Projection.Kind == scene3d.ProjectionOrthographic {
		dist := radius*2.5 + 1.0
		cp.Pos = center.Sub(fwd.Scale(dist))
		cp.Projection.OrthoHeight = framedOrthoHeight(bounds, cp.Right(), cp.Up(), aspect, 1.15)
		cp.Projection.Near = 0.05
		cp.Projection.Far = max(cp.Projection.Far, radius*6+20)
		return &cp
	}
	fovY := cp.Projection.FOVY
	if fovY <= 0 {
		fovY = math3d.DegToRad(40)
	}
	halfV := float64(fovY) * 0.5
	halfH := math.Atan(math.Tan(halfV) * float64(aspect))
	halfMin := math.Min(halfV, halfH)
	dist := float32((float64(radius) / math.Sin(halfMin)) * 1.15)
	cp.Pos = center.Sub(fwd.Scale(dist))
	cp.Projection.Near = nearPlane(dist)
	cp.Projection.Far = max(cp.Projection.Far, dist+radius*4+20)
	return &cp
}

// TurntableCamera builds a perspective camera orbiting bounds at azimuth angleRad (0 = +Z front) and elevation elevRad.
func TurntableCamera(bounds math3d.AABB, angleRad, elevRad, fovDeg, aspect float32) *scene3d.Camera {
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	if fovDeg <= 0 {
		fovDeg = 40
	}
	return perspectiveFramingCamera(bounds, turntableDir(angleRad, elevRad), math3d.Vec3{Y: 1}, fovDeg, aspect, TurntableMargin)
}

// TurntableMargin is the space TurntableCamera leaves around the bounding sphere: it stands this many times the distance at which the sphere just fits.
const TurntableMargin = 1.15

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
		return framingDistance(frameRadius(bounds.Size()), fovY, aspect, margin)
	}
	tanV := math.Tan(float64(fovY) * 0.5)
	tanH := tanV * float64(aspect)
	center := bounds.Center()
	dist := float64(MinFrameRadius)
	for i := range max(frames, 1) {
		dir := turntableDir(float32(2*math.Pi*float64(i))/float32(max(frames, 1)), elevRad)
		right := dir.Scale(-1).Cross(math3d.Vec3{Y: 1}).Norm()
		up := right.Cross(dir.Scale(-1))
		for _, c := range boxCorners(bounds) {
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
	radius := frameRadius(bounds.Size())
	cam := scene3d.NewPerspectiveCamera(center.Add(turntableDir(angleRad, elevRad).Scale(dist)), math3d.DegToRad(fovDeg), aspect, nearPlane(dist), dist+radius*4+20)
	cam.LookAt(center, math3d.Vec3{Y: 1})
	return cam
}

func turntableDir(angleRad, elevRad float32) math3d.Vec3 {
	cosE := float32(math.Cos(float64(elevRad)))
	sinE := float32(math.Sin(float64(elevRad)))
	sinA := float32(math.Sin(float64(angleRad)))
	cosA := float32(math.Cos(float64(angleRad)))
	return math3d.Vec3{X: cosE * sinA, Y: sinE, Z: cosE * cosA}.Norm()
}

func boxCorners(b math3d.AABB) [8]math3d.Vec3 {
	return [8]math3d.Vec3{
		{X: b.Min.X, Y: b.Min.Y, Z: b.Min.Z},
		{X: b.Max.X, Y: b.Min.Y, Z: b.Min.Z},
		{X: b.Min.X, Y: b.Max.Y, Z: b.Min.Z},
		{X: b.Max.X, Y: b.Max.Y, Z: b.Min.Z},
		{X: b.Min.X, Y: b.Min.Y, Z: b.Max.Z},
		{X: b.Max.X, Y: b.Min.Y, Z: b.Max.Z},
		{X: b.Min.X, Y: b.Max.Y, Z: b.Max.Z},
		{X: b.Max.X, Y: b.Max.Y, Z: b.Max.Z},
	}
}

// MinFrameRadius, in metres, keeps a camera framing a point or an empty box somewhere to stand. It is far below any printable part, so framing scales with the bounds and a 5 mm part fills the frame as a 5 m one does.
const MinFrameRadius = 1e-4

// frameRadius is the radius of the sphere around a box of size that a framing camera keeps in view.
func frameRadius(size math3d.Vec3) float32 {
	return max(size.Len()*0.5, MinFrameRadius)
}

// nearPlane is a perspective camera's near plane at dist from what it looks at: a fixed fraction of the distance, so a millimetre part stays in front of it and the depth range keeps the same precision at every scale.
func nearPlane(dist float32) float32 {
	return dist * 0.01
}

func perspectiveFramingCamera(bounds math3d.AABB, dir, up math3d.Vec3, fovDeg, aspect, margin float32) *scene3d.Camera {
	center := bounds.Center()
	size := bounds.Size()
	radius := frameRadius(size)
	fovY := math3d.DegToRad(fovDeg)
	dist := framingDistance(radius, fovY, aspect, margin)
	pos := center.Add(dir.Scale(dist))
	near := nearPlane(dist)
	far := dist + radius*4 + 20
	cam := scene3d.NewPerspectiveCamera(pos, fovY, aspect, near, far)
	cam.LookAt(center, up)
	return cam
}

// framingDistance is how far from a sphere of radius a perspective camera of vertical fovY (radians) stands for the sphere to fit the narrower of its two fields of view, times margin.
func framingDistance(radius, fovY, aspect, margin float32) float32 {
	halfV := float64(fovY) * 0.5
	halfH := math.Atan(math.Tan(halfV) * float64(aspect))
	halfMin := math.Min(halfV, halfH)
	return float32((float64(radius) / math.Sin(halfMin)) * float64(margin))
}

func framedOrthoHeight(bounds math3d.AABB, right, up math3d.Vec3, aspect, margin float32) float32 {
	corners := boxCorners(bounds)
	minR, maxR := float32(math.Inf(1)), float32(math.Inf(-1))
	minU, maxU := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, c := range corners {
		pr := c.Dot(right)
		pu := c.Dot(up)
		minR, maxR = min(minR, pr), max(maxR, pr)
		minU, maxU = min(minU, pu), max(maxU, pu)
	}
	projW := max(maxR-minR, 2*MinFrameRadius)
	projH := max(maxU-minU, 2*MinFrameRadius)
	return max(projH, projW/aspect) * margin
}

// FocalLengthToFOVDeg converts a 35mm full-frame camera focal length in millimetres (24 mm vertical sensor height, matching Blender's default full-frame sensor) to vertical field of view in degrees.
func FocalLengthToFOVDeg(mm float64) float32 {
	if mm <= 0 {
		return 40
	}
	return float32(2.0 * math.Atan(12.0/mm) * 180.0 / math.Pi)
}

func safeUp(dir math3d.Vec3) math3d.Vec3 {
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			return math3d.Vec3{Z: -1}
		}
		return math3d.Vec3{Z: 1}
	}
	return math3d.Vec3{Y: 1}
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
	up := safeUp(dir)
	if dist <= 0 {
		return perspectiveFramingCamera(bounds, dir, up, fovDeg, aspect, 1.15)
	}
	center := bounds.Center()
	radius := frameRadius(bounds.Size())
	pos := center.Add(dir.Scale(dist))
	near := nearPlane(dist)
	far := max(dist+radius*4+20, dist*4+50)
	cam := scene3d.NewPerspectiveCamera(pos, math3d.DegToRad(fovDeg), aspect, near, far)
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
	up := safeUp(dir)
	fovY := math3d.DegToRad(fovDeg)
	radius := frameRadius(bounds.Size()) + center.Sub(bounds.Center()).Len()
	if dist <= 0 {
		dist = framingDistance(radius, fovY, aspect, 1.15)
	}
	pos := center.Add(dir.Scale(dist))
	far := max(dist+radius*4+20, dist*4+50)
	cam := scene3d.NewPerspectiveCamera(pos, fovY, aspect, nearPlane(dist), far)
	cam.LookAt(center, up)
	return cam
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
	near := nearPlane(dist)
	far := max(dist*10+100, 500)
	cam := scene3d.NewPerspectiveCamera(pos, math3d.DegToRad(fovDeg), aspect, near, far)
	cam.LookAt(target, safeUp(dir))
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
		cp.LookAt(target, safeUp(delta.Norm()))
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
		cp.Projection.FOVY = math3d.DegToRad(FocalLengthToFOVDeg(mm))
	}
	return &cp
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
	up := safeUp(dir)

	center := bounds.Center()
	radius := frameRadius(bounds.Size())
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
