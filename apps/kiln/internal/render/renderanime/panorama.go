package renderanime

import (
	"errors"
	"image"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// PanoramaFrame renders six 90-degree faces through s (which must be opened at size F x F) from cam and resamples them into an outW x outH equirectangular image.
// ErrEmptyRender is returned only when all six faces were empty.
func (s *Session) PanoramaFrame(cam *scene3d.Camera, outW, outH int) (image.Image, *image.RGBA, renderlookdev.Stats, error) {
	if s.closed {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: PanoramaFrame on a closed session")
	}
	if cam == nil {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: nil camera")
	}
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: panorama requires a perspective camera")
	}
	start := time.Now()
	faceCams := renderpasses.PanoramaFaceCameras(cam)

	var (
		faces8  [6]*image.RGBA
		faces16 [6]*image.RGBA64
		totalSt = renderlookdev.Stats{
			Width:            outW,
			Height:           outH,
			SS:               s.opts.SS,
			MSAA:             s.opts.MSAA,
			FXAA:             s.opts.FXAA == rendercore.FXAAOn,
			FogShadowSamples: s.opts.FogShadowSamples,
		}
		emptyCount int
	)

	for i := range 6 {
		img, preview, st, err := s.FrameImage(faceCams[i])
		if errors.Is(err, rendercore.ErrEmptyRender) {
			emptyCount++
		} else if err != nil {
			return nil, nil, renderlookdev.Stats{}, err
		}
		totalSt.TotalItems = max(totalSt.TotalItems, st.TotalItems)
		totalSt.VisibleItems += st.VisibleItems
		totalSt.CulledItems += st.CulledItems
		totalSt.DrawCalls += st.DrawCalls
		totalSt.Triangles += st.Triangles
		totalSt.Particles += st.Particles
		totalSt.Emitters = max(totalSt.Emitters, st.Emitters)

		// Always copy each face because the software renderer's surface buffer is reused on the next face.
		cp8 := image.NewRGBA(preview.Bounds())
		copy(cp8.Pix, preview.Pix)
		faces8[i] = cp8
		if img16, ok := img.(*image.RGBA64); ok {
			cp16 := image.NewRGBA64(img16.Bounds())
			copy(cp16.Pix, img16.Pix)
			faces16[i] = cp16
		}
	}

	preview := renderpasses.ResampleEquirectRGBA(faces8, outW, outH)
	var out image.Image = preview
	if s.opts.Format == rendercore.FormatPNG16 {
		out = renderpasses.ResampleEquirectRGBA64(faces16, outW, outH)
	}
	totalSt.Elapsed = time.Since(start)
	if emptyCount == 6 {
		return out, preview, totalSt, rendercore.ErrEmptyRender
	}
	return out, preview, totalSt, nil
}
