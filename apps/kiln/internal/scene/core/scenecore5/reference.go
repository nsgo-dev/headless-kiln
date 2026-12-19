package scenecore5

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ReferenceView is one reference image: an orthographic view placed by its scale and anchor, or a perspective view seen through its camera.
type ReferenceView struct {
	View  string `yaml:"view"`  // front, back, right, left, top, bottom or perspective
	Image string `yaml:"image"` // PNG or JPEG, relative to the reference file
	// Color is an optional PNG or JPEG of the view in colour, relative to the reference file, the size of the view's rectangle and aligned with it pixel for pixel; kiln project paints from it, and from the rectangle of Image when it is empty.
	Color string `yaml:"color"`
	// Rect is an optional x, y, w, h sub-rectangle of the image in pixels; nil uses the whole image.
	Rect []int `yaml:"rect"`
	// MetresPerPixel is the reference's scale: the world size of one image pixel.
	MetresPerPixel float64                    `yaml:"metresPerPixel"`
	Anchor         scenecore3.ReferenceAnchor `yaml:"anchor"`
	// Background is an optional '#rrggbb' colour of the background of an image without alpha; empty uses the rectangle's top-left pixel.
	Background string `yaml:"background"`
	// Camera is a perspective view's camera, which kiln reference -perspective solves from Solve.
	Camera *ReferenceCamera `yaml:"camera"`
	// Solve is what kiln reference -perspective matches a perspective view's camera to.
	Solve *ReferenceSolve `yaml:"solve"`
}

// ReferenceCamera is the pinhole camera a perspective reference was seen through, with square pixels and the view's rectangle as its frame.
type ReferenceCamera struct {
	Position []float64 `yaml:"position"`
	// Rotation is rotX, rotY and rotZ in radians, applied as a scene object's are, of a camera looking down its local -Z with +Y up.
	Rotation []float64 `yaml:"rotation"`
	// FOV is the vertical field of view in degrees.
	FOV float64 `yaml:"fov"`
	// PrincipalPoint is where the optical axis meets the rectangle, in pixels from its top-left corner; nil is its centre.
	PrincipalPoint []float64 `yaml:"principalPoint"`
}

// ReferenceSolve is the image measurements a perspective camera is matched to: vanishing lines, with an optional origin and scale, or point correspondences.
type ReferenceSolve struct {
	Lines          *ReferenceLines  `yaml:"lines"`
	Points         []ReferenceMatch `yaml:"points"`
	PrincipalPoint []float64        `yaml:"principalPoint"`
	// Origin is the pixel the world origin appears at; nil is the principal point.
	Origin []float64       `yaml:"origin"`
	Scale  *ReferenceScale `yaml:"scale"`
}

// ReferenceLines holds image segments [x1, y1, x2, y2] along each world axis, each drawn from the axis's negative end towards its positive one.
type ReferenceLines struct {
	X [][]float64 `yaml:"x"`
	Y [][]float64 `yaml:"y"`
	Z [][]float64 `yaml:"z"`
}

// ReferenceScale is a known length along a world axis: From and To are the pixels of two points on the axis's line through the origin, Length metres apart.
type ReferenceScale struct {
	Axis   string    `yaml:"axis"`
	From   []float64 `yaml:"from"`
	To     []float64 `yaml:"to"`
	Length float64   `yaml:"length"`
}

// ReferenceMatch is one point correspondence: the pixel Pixel shows the model point Point.
type ReferenceMatch struct {
	Pixel []float64 `yaml:"pixel"`
	Point []float64 `yaml:"point"`
}

// OrthoPixelRay is the ray through image point (x, y) of a w x h view of the orthographic camera cam, in pixels from the top-left corner (pixel edges, so a pixel's centre is at +0.5): its origin on the plane through the camera's position, and its unit direction, the camera's forward. It is computed in float64 from the camera's basis rather than through the float32 inverse view-projection matrix.
func OrthoPixelRay(cam *scene3d.Camera, w, h int, x, y float64) (origin, dir [3]float64) {
	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	origin = scenecore3.Vec3Add(scenecore3.V64(cam.Pos), scenecore3.Vec3Scale(scenecore3.V64(cam.Right()), (x-float64(w)/2)*pw))
	origin = scenecore3.Vec3Add(origin, scenecore3.Vec3Scale(scenecore3.V64(cam.Up()), (float64(h)/2-y)*ph))
	return origin, scenecore3.V64(cam.Forward())
}

// PerspectiveIntrinsics is the horizontal and vertical focal lengths and the principal point, in pixels from the top-left corner, of a w x h view of the perspective camera cam, as its projection matrix draws it, lens shift included.
func PerspectiveIntrinsics(cam *scene3d.Camera, w, h int) (fx, fy, cx, cy float64) {
	t := math.Tan(float64(cam.Projection.FOVY) / 2)
	a := float64(cam.Projection.Aspect)
	m := max(a, 1)
	fx, fy = float64(w)/(2*t*a), float64(h)/(2*t)
	cx = float64(w)/2 - float64(cam.Projection.ShiftX)*m/a*float64(w)
	cy = float64(h)/2 + float64(cam.Projection.ShiftY)*m*float64(h)
	return fx, fy, cx, cy
}

// PixelRay is the ray through image point (x, y) of a w x h view of cam, in pixels from the top-left corner: OrthoPixelRay for an orthographic camera, and for a perspective one the ray from the camera's position, its direction a unit vector. A point at distance t along it is origin + t dir in either case.
func PixelRay(cam *scene3d.Camera, w, h int, x, y float64) (origin, dir [3]float64) {
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		return OrthoPixelRay(cam, w, h, x, y)
	}
	fx, fy, cx, cy := PerspectiveIntrinsics(cam, w, h)
	d := scenecore3.Vec3Add(scenecore3.Vec3Scale(scenecore3.V64(cam.Right()), (x-cx)/fx), scenecore3.Vec3Scale(scenecore3.V64(cam.Up()), (cy-y)/fy))
	d = scenecore3.Vec3Add(d, scenecore3.V64(cam.Forward()))
	l := math.Sqrt(scenecore3.Vec3Dot(d, d))
	return scenecore3.V64(cam.Pos), scenecore3.Vec3Scale(d, 1/l)
}
