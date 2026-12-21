package renderanime

import (
	"encoding/binary"
	"errors"
	"image"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FrameLinear renders the scene into the linear RGBA16Float target and returns both the unclamped scene-referred *LinearImage (preserving values > 1.0) and a tone-mapped 8-bit *image.RGBA preview.
func (s *Session) FrameLinear(cam *scene3d.Camera) (*renderpasses.LinearImage, *image.RGBA, renderlookdev.Stats, error) {
	if s.closed {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: FrameLinear on a closed session")
	}
	if cam == nil {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: nil camera")
	}
	if s.hdrRT == nil {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: FrameLinear requires a linear HDR format (hdr or exr)")
	}
	_, preview, st, err := s.Frame16(cam)
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, nil, renderlookdev.Stats{}, err
	}
	rw, rh := s.outW()*s.opts.SS, s.outH()*s.opts.SS
	lin := s.resolveLinear(s.readScratch, rw, rh)
	return lin, preview, st, err
}

// resolveLinear decodes the rw x rh RGBA16Float buffer into unclamped linear float32 RGBA, compositing the linear background when not transparent and box-averaging each SS x SS block in linear space.
func (s *Session) resolveLinear(raw []byte, rw, rh int) *renderpasses.LinearImage {
	skyColor := s.built.Environment.SkyColor
	isColorSky := s.built.Environment.SkyKind == sceneformat.SkyColor
	clearC := rendercore.Rgba8(rendercore.ClearColor)
	clearR := renderpasses.SrgbToLinear(float32(clearC.R) / 255.0)
	clearG := renderpasses.SrgbToLinear(float32(clearC.G) / 255.0)
	clearB := renderpasses.SrgbToLinear(float32(clearC.B) / 255.0)

	linear := make([][4]float32, rw*rh)
	for i := range rw * rh {
		off := i * 8
		hr := rendercore.SanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+0:])))
		hg := rendercore.SanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+2:])))
		hb := rendercore.SanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+4:])))
		ha := rendercore.Clamp01f32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+6:])))

		switch {
		case s.opts.Transparent:
			linear[i] = [4]float32{hr, hg, hb, ha}
		case isColorSky:
			inv := 1 - ha
			linear[i] = [4]float32{hr + inv*skyColor.X, hg + inv*skyColor.Y, hb + inv*skyColor.Z, 1}
		default:
			inv := 1 - ha
			linear[i] = [4]float32{hr + inv*clearR, hg + inv*clearG, hb + inv*clearB, 1}
		}
		if s.glare != nil {
			// Premultiplied output carries the glare where the scene drew, weighted by its coverage, as the tone-mapped image does.
			k := float32(1)
			if s.opts.Transparent {
				k = ha
			}
			linear[i][0] += k * s.glare[3*i]
			linear[i][1] += k * s.glare[3*i+1]
			linear[i][2] += k * s.glare[3*i+2]
		}
	}

	w, h, ss := s.outW(), s.outH(), s.opts.SS
	out := renderpasses.NewLinearImage(w, h)
	invArea := float32(1.0 / float64(ss*ss))
	for y := range h {
		for x := range w {
			var sum [4]float32
			for sy := range ss {
				row := (y*ss + sy) * rw
				for sx := range ss {
					p := linear[row+x*ss+sx]
					sum[0] += p[0]
					sum[1] += p[1]
					sum[2] += p[2]
					sum[3] += p[3]
				}
			}
			dst := (y*w + x) * 4
			out.Pix[dst+0] = sum[0] * invArea
			out.Pix[dst+1] = sum[1] * invArea
			out.Pix[dst+2] = sum[2] * invArea
			out.Pix[dst+3] = sum[3] * invArea
		}
	}
	return out
}

// PanoramaFrameLinear renders six 90-degree linear HDR cube faces through s and resamples them into a W x H equirectangular LinearImage alongside an 8-bit preview.
func (s *Session) PanoramaFrameLinear(cam *scene3d.Camera, outW, outH int) (*renderpasses.LinearImage, *image.RGBA, renderlookdev.Stats, error) {
	if s.closed {
		return nil, nil, renderlookdev.Stats{}, errors.New("render: PanoramaFrameLinear on a closed session")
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
		faces8   [6]*image.RGBA
		facesLin [6]*renderpasses.LinearImage
		totalSt  = renderlookdev.Stats{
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
		lin, preview, st, err := s.FrameLinear(faceCams[i])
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
		cp8 := image.NewRGBA(preview.Bounds())
		copy(cp8.Pix, preview.Pix)
		faces8[i] = cp8
		facesLin[i] = lin
	}
	preview := renderpasses.ResampleEquirectRGBA(faces8, outW, outH)
	linOut := renderpasses.ResampleEquirectLinear(facesLin, outW, outH)
	totalSt.Elapsed = time.Since(start)
	if emptyCount == 6 {
		return linOut, preview, totalSt, rendercore.ErrEmptyRender
	}
	return linOut, preview, totalSt, nil
}
