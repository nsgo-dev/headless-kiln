package renderpasses

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// depthFitWidth is the width in pixels of the G-buffer a DepthFit measures a view with.
	depthFitWidth = 160
	// depthFitPad is the share of the measured range left on either side of it, for what the small G-buffer missed.
	depthFitPad = 0.02
)

// DepthFit is the range of view depths a set of views shows, which a depth pass spreads its levels over: a camera's own planes reach far past the scene, and mapping them leaves a picture of a few levels.
type DepthFit struct {
	near, far float32
	views     int
}

// Add widens the fit to what cam sees of b in its current pose, in a picture of the given aspect ratio.
func (f *DepthFit) Add(b *scenemodel.Built, cam *scene3d.Camera, aspect float32) {
	if b == nil || cam == nil || !(aspect > 0) {
		return
	}
	h := max(1, int(math.Round(float64(depthFitWidth/aspect))))
	gb := RenderGBuffer(b, cam, depthFitWidth, h, image.Rectangle{})
	lo, hi := float32(math.Inf(1)), float32(0)
	for i, hit := range gb.Hit {
		if hit {
			lo, hi = min(lo, gb.ViewZ[i]), max(hi, gb.ViewZ[i])
		}
	}
	if hi <= 0 || lo > hi {
		return
	}
	pad := max(depthFitPad*(hi-lo), 1e-3*hi)
	lo, hi = max(lo-pad, cam.Projection.Near, 1e-4*hi), hi+pad
	if f.views == 0 {
		f.near, f.far = lo, hi
	} else {
		f.near, f.far = min(f.near, lo), max(f.far, hi)
	}
	f.views++
}

// Range returns the fitted near and far view depths, or false when no view showed any geometry.
func (f *DepthFit) Range() (near, far float32, ok bool) {
	return f.near, f.far, f.views > 0 && f.near > 0 && f.far > f.near
}
