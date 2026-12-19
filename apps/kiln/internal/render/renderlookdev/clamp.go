package renderlookdev

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// ClampCameraImage clamps extreme bright linear HDR pixels in ci whose luminance exceeds maxLuminance,
// scaling RGB uniformly so hue is preserved while Monte Carlo fireflies are suppressed before denoising
// and tone-mapping. A non-positive maxLuminance returns ci unchanged.
func ClampCameraImage(ci *lightbake.CameraImage, maxLuminance float32) *lightbake.CameraImage {
	if ci == nil || maxLuminance <= 0 || math.IsNaN(float64(maxLuminance)) || math.IsInf(float64(maxLuminance), 0) || len(ci.Pix) == 0 {
		return ci
	}
	maxL := float64(maxLuminance)
	out := *ci
	out.Pix = make([]math3d.Vec3, len(ci.Pix))
	for i, c := range ci.Pix {
		c.X = sanitizeRadianceComponent(c.X, maxLuminance)
		c.Y = sanitizeRadianceComponent(c.Y, maxLuminance)
		c.Z = sanitizeRadianceComponent(c.Z, maxLuminance)
		l := Vec3Luma(c)
		if l > maxL && l > 1e-12 {
			scale := float32(maxL / l)
			c = c.Scale(scale)
		}
		out.Pix[i] = c
	}
	return &out
}

func sanitizeRadianceComponent(v, maxLuminance float32) float32 {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, -1) {
		return 0
	}
	if math.IsInf(f, 1) {
		return maxLuminance
	}
	return v
}
