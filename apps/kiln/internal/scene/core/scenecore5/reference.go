package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// ReferenceView is one orthographic reference image.
type ReferenceView struct {
	View  string `yaml:"view"`  // front, back, right, left, top or bottom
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
}

// OrthoPixelRay is the ray through image point (x, y) of a w x h view of the orthographic camera cam, in pixels from the top-left corner (pixel edges, so a pixel's centre is at +0.5): its origin on the plane through the camera's position, and its unit direction, the camera's forward. It is computed in float64 from the camera's basis rather than through the float32 inverse view-projection matrix.
func OrthoPixelRay(cam *scene3d.Camera, w, h int, x, y float64) (origin, dir [3]float64) {
	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	origin = scenecore3.Vec3Add(scenecore3.V64(cam.Pos), scenecore3.Vec3Scale(scenecore3.V64(cam.Right()), (x-float64(w)/2)*pw))
	origin = scenecore3.Vec3Add(origin, scenecore3.Vec3Scale(scenecore3.V64(cam.Up()), (float64(h)/2-y)*ph))
	return origin, scenecore3.V64(cam.Forward())
}
