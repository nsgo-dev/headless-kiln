package renderlookdev

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// Stereoscopic 3D output modes.
const (
	StereoSBS      = "sbs"      // side-by-side (2W x H)
	StereoTB       = "tb"       // top-bottom (W x 2H)
	StereoAnaglyph = "anaglyph" // red-cyan anaglyph (W x H)
	DefaultIPD     = 0.065      // 65 mm interocular distance (Blender default)
)

// ValidateStereo checks that mode is "", "sbs", "tb", or "anaglyph".
func ValidateStereo(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", StereoSBS, StereoTB, StereoAnaglyph:
		return nil
	default:
		return fmt.Errorf("stereo must be sbs, tb or anaglyph, got %q", mode)
	}
}

// StereoCameras builds left and right eye cameras offset by ±ipd/2 along cam's right axis.
// When convergence > 0, both eyes toe-in to converge at distance convergence along cam's forward ray; otherwise they stay parallel.
func StereoCameras(cam *scene3d.Camera, ipd, convergence float32) (left, right *scene3d.Camera) {
	l := *cam
	r := *cam
	off := cam.Right().Scale(ipd * 0.5)
	l.Pos = cam.Pos.Sub(off)
	r.Pos = cam.Pos.Add(off)
	if convergence > 0 {
		target := cam.Pos.Add(cam.Forward().Scale(convergence))
		up := cam.Up()
		l.LookAt(target, up)
		r.LookAt(target, up)
	}
	return &l, &r
}

// ComposeStereoRGBA combines left and right W x H RGBA renders into a single stereoscopic RGBA image according to mode.
func ComposeStereoRGBA(left, right *image.RGBA, mode string) *image.RGBA {
	w, h := left.Bounds().Dx(), left.Bounds().Dy()
	switch mode {
	case StereoSBS:
		out := image.NewRGBA(image.Rect(0, 0, w*2, h))
		for y := range h {
			copy(out.Pix[out.PixOffset(0, y):out.PixOffset(w, y)], left.Pix[left.PixOffset(0, y):left.PixOffset(w, y)])
			copy(out.Pix[out.PixOffset(w, y):out.PixOffset(w*2, y)], right.Pix[right.PixOffset(0, y):right.PixOffset(w, y)])
		}
		return out
	case StereoTB:
		out := image.NewRGBA(image.Rect(0, 0, w, h*2))
		for y := range h {
			copy(out.Pix[out.PixOffset(0, y):out.PixOffset(w, y)], left.Pix[left.PixOffset(0, y):left.PixOffset(w, y)])
			copy(out.Pix[out.PixOffset(0, h+y):out.PixOffset(w, h+y)], right.Pix[right.PixOffset(0, y):right.PixOffset(w, y)])
		}
		return out
	default: // StereoAnaglyph (red from left eye, green+blue from right eye)
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				cl := left.RGBAAt(x, y)
				cr := right.RGBAAt(x, y)
				out.SetRGBA(x, y, color.RGBA{R: cl.R, G: cr.G, B: cr.B, A: max(cl.A, cr.A)})
			}
		}
		return out
	}
}

// ComposeStereoRGBA64 combines left and right W x H 16-bit RGBA64 renders into a single stereoscopic RGBA64 image according to mode.
func ComposeStereoRGBA64(left, right *image.RGBA64, mode string) *image.RGBA64 {
	w, h := left.Bounds().Dx(), left.Bounds().Dy()
	switch mode {
	case StereoSBS:
		out := image.NewRGBA64(image.Rect(0, 0, w*2, h))
		for y := range h {
			copy(out.Pix[out.PixOffset(0, y):out.PixOffset(w, y)], left.Pix[left.PixOffset(0, y):left.PixOffset(w, y)])
			copy(out.Pix[out.PixOffset(w, y):out.PixOffset(w*2, y)], right.Pix[right.PixOffset(0, y):right.PixOffset(w, y)])
		}
		return out
	case StereoTB:
		out := image.NewRGBA64(image.Rect(0, 0, w, h*2))
		for y := range h {
			copy(out.Pix[out.PixOffset(0, y):out.PixOffset(w, y)], left.Pix[left.PixOffset(0, y):left.PixOffset(w, y)])
			copy(out.Pix[out.PixOffset(0, h+y):out.PixOffset(w, h+y)], right.Pix[right.PixOffset(0, y):right.PixOffset(w, y)])
		}
		return out
	default: // StereoAnaglyph
		out := image.NewRGBA64(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				cl := left.RGBA64At(x, y)
				cr := right.RGBA64At(x, y)
				out.SetRGBA64(x, y, color.RGBA64{R: cl.R, G: cr.G, B: cr.B, A: max(cl.A, cr.A)})
			}
		}
		return out
	}
}
