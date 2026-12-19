package scenecore4

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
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

func NodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func IsDescendantOrSelf(node, ancestor *scene3d.Node) bool {
	for cur := node; cur != nil; cur = cur.Parent() {
		if cur == ancestor {
			return true
		}
	}
	return false
}

// TurntableMargin is the space TurntableCamera leaves around the bounding sphere: it stands this many times the distance at which the sphere just fits.
const TurntableMargin = 1.15

func TurntableDir(angleRad, elevRad float32) math3d.Vec3 {
	cosE := float32(math.Cos(float64(elevRad)))
	sinE := float32(math.Sin(float64(elevRad)))
	sinA := float32(math.Sin(float64(angleRad)))
	cosA := float32(math.Cos(float64(angleRad)))
	return math3d.Vec3{X: cosE * sinA, Y: sinE, Z: cosE * cosA}.Norm()
}

func BoxCorners(b math3d.AABB) [8]math3d.Vec3 {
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

// nearPlane is a perspective camera's near plane at dist from what it looks at: a fixed fraction of the distance, so a millimetre part stays in front of it and the depth range keeps the same precision at every scale.
func NearPlane(dist float32) float32 {
	return dist * 0.01
}

// framingDistance is how far from a sphere of radius a perspective camera of vertical fovY (radians) stands for the sphere to fit the narrower of its two fields of view, times margin.
func FramingDistance(radius, fovY, aspect, margin float32) float32 {
	halfV := float64(fovY) * 0.5
	halfH := math.Atan(math.Tan(halfV) * float64(aspect))
	halfMin := math.Min(halfV, halfH)
	return float32((float64(radius) / math.Sin(halfMin)) * float64(margin))
}

// FocalLengthToFOVDeg converts a 35mm full-frame camera focal length in millimetres (24 mm vertical sensor height, matching Blender's default full-frame sensor) to vertical field of view in degrees.
func FocalLengthToFOVDeg(mm float64) float32 {
	if mm <= 0 {
		return 40
	}
	return float32(2.0 * math.Atan(12.0/mm) * 180.0 / math.Pi)
}

func SafeUp(dir math3d.Vec3) math3d.Vec3 {
	if math.Abs(float64(dir.Y)) > 0.995 {
		if dir.Y > 0 {
			return math3d.Vec3{Z: -1}
		}
		return math3d.Vec3{Z: 1}
	}
	return math3d.Vec3{Y: 1}
}
