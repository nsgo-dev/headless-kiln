package render

import (
	"image"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// DefaultDenoiseMinAlbedo is the per-channel lower clamp applied to surface albedo when demodulating path-traced radiance into irradiance before À-Trous filtering.
const DefaultDenoiseMinAlbedo float32 = 0.05

// DenoiseOptions configures the deterministic 5-level À-Trous edge-stopping wavelet denoiser.
type DenoiseOptions struct {
	// AlbedoDemodulation enables Cycles/OIDN-style albedo demodulation: divide shaded radiance by clamped surface albedo, filter pure irradiance, then multiply back by crisp albedo so fine texture detail survives low-SPP denoising.
	AlbedoDemodulation bool
	// MinAlbedo clamps the demodulation divisor per channel (defaults to DefaultDenoiseMinAlbedo when <= 0).
	MinAlbedo float32
}

// DenoiseCameraImageWithOptions denoises linear HDR path-traced radiance ci according to opts.
// When opts.AlbedoDemodulation is false, it matches DenoiseCameraImage exactly.
func DenoiseCameraImageWithOptions(
	b *scenemodel.Built,
	cam *scene3d.Camera,
	fullW, fullH int,
	region image.Rectangle,
	ci *lightbake.CameraImage,
	opts DenoiseOptions,
) *lightbake.CameraImage {
	if !opts.AlbedoDemodulation {
		return DenoiseCameraImage(b, cam, fullW, fullH, region, ci)
	}
	if ci == nil || ci.Width <= 0 || ci.Height <= 0 || len(ci.Pix) != ci.Width*ci.Height {
		return ci
	}
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	minAlb := opts.MinAlbedo
	if minAlb <= 0 {
		minAlb = DefaultDenoiseMinAlbedo
	}

	gb := RenderGBuffer(b, cam, fullW, fullH, region)
	if gb == nil || gb.W != ci.Width || gb.H != ci.Height {
		return DenoiseCameraImage(b, cam, fullW, fullH, region, ci)
	}

	w, h := ci.Width, ci.Height
	nPix := w * h
	irrad := make([]math3d.Vec3, nPix)
	denom := make([]math3d.Vec3, nPix)
	for i := range nPix {
		c := ci.Pix[i]
		if gb.ObjID[i] == 0 {
			irrad[i] = c
			continue
		}
		a := gb.Albedo[i]
		d := math3d.Vec3{
			X: max(a.X, minAlb),
			Y: max(a.Y, minAlb),
			Z: max(a.Z, minAlb),
		}
		denom[i] = d
		irrad[i] = math3d.Vec3{
			X: c.X / d.X,
			Y: c.Y / d.Y,
			Z: c.Z / d.Z,
		}
	}

	filtered := atrousFilterRadiance(b, irrad, gb.Pos, gb.Normal, gb.ObjID, w, h)
	out := make([]math3d.Vec3, nPix)
	for i := range nPix {
		if gb.ObjID[i] == 0 {
			out[i] = filtered[i]
			continue
		}
		f := filtered[i]
		d := denom[i]
		out[i] = math3d.Vec3{
			X: f.X * d.X,
			Y: f.Y * d.Y,
			Z: f.Z * d.Z,
		}
	}
	return &lightbake.CameraImage{Width: w, Height: h, Pix: out}
}
