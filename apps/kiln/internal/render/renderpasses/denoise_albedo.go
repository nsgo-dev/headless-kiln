package renderpasses

import (
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DenoiseCameraImageWithOptions denoises linear HDR path-traced radiance ci according to opts. When opts.AlbedoDemodulation is false, it matches DenoiseCameraImageOn with opts.GPU and opts.Filter exactly. Only the GPU filter fails.
func DenoiseCameraImageWithOptions(
	b *scenemodel.Built,
	cam *scene3d.Camera,
	fullW, fullH int,
	region image.Rectangle,
	ci *lightbake.CameraImage,
	opts renderlookdev.DenoiseOptions,
) (*lightbake.CameraImage, error) {
	if !opts.AlbedoDemodulation {
		return renderlookdev.DenoiseCameraImageOn(opts.GPU, b, cam, fullW, fullH, region, ci, opts.Filter)
	}
	if ci == nil || ci.Width <= 0 || ci.Height <= 0 || len(ci.Pix) != ci.Width*ci.Height {
		return ci, nil
	}
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	minAlb := opts.MinAlbedo
	if minAlb <= 0 {
		minAlb = renderlookdev.DefaultDenoiseMinAlbedo
	}

	gb := RenderGBuffer(b, cam, fullW, fullH, region)
	if gb == nil || gb.W != ci.Width || gb.H != ci.Height {
		return renderlookdev.DenoiseCameraImageOn(opts.GPU, b, cam, fullW, fullH, region, ci, opts.Filter)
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

	filtered, err := renderlookdev.FilterRadianceOn(opts.GPU, opts.Filter, b, irrad, gb.Pos, gb.Normal, gb.ObjID, w, h)
	if err != nil {
		return nil, err
	}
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
	return &lightbake.CameraImage{Width: w, Height: h, Pix: out}, nil
}
