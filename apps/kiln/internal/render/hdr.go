package render

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"time"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// LinearImage holds unclamped scene-referred linear RGBA float32 pixels in row-major top-down order.
type LinearImage struct {
	Width, Height int
	Pix           []float32 // len == Width * Height * 4 (R, G, B, A)
}

// NewLinearImage allocates a Width x Height linear RGBA float32 image.
func NewLinearImage(w, h int) *LinearImage {
	return &LinearImage{Width: w, Height: h, Pix: make([]float32, w*h*4)}
}

// LinearFromCameraImage converts a path-traced linear RGB CameraImage into a LinearImage with alpha 1.
func LinearFromCameraImage(ci *lightbake.CameraImage) *LinearImage {
	if ci == nil {
		return nil
	}
	out := NewLinearImage(ci.Width, ci.Height)
	for i, p := range ci.Pix {
		off := i * 4
		out.Pix[off+0] = sanitizeF32(p.X)
		out.Pix[off+1] = sanitizeF32(p.Y)
		out.Pix[off+2] = sanitizeF32(p.Z)
		out.Pix[off+3] = 1
	}
	return out
}

// PixelHashLinear returns the SHA-256 hex digest of img's linear float32 RGBA pixels in canonical little-endian IEEE-754 order (canonicalising -0.0 to +0.0).
func PixelHashLinear(img *LinearImage) string {
	h := sha256.New()
	var buf [4]byte
	for _, v := range img.Pix {
		if v == 0 {
			v = 0
		}
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EncodeHDR writes img in Radiance RGBE (.hdr) format via render3d.EncodeHDR.
func EncodeHDR(w io.Writer, img *LinearImage) error {
	if img == nil || img.Width <= 0 || img.Height <= 0 || len(img.Pix) != img.Width*img.Height*4 {
		return errors.New("render: invalid LinearImage for HDR encoding")
	}
	hdr, err := render3d.NewHDRImage(img.Width, img.Height)
	if err != nil {
		return err
	}
	for i := range img.Width * img.Height {
		off := i * 4
		hdr.RGB[i] = [3]float32{
			max(float32(0), sanitizeF32(img.Pix[off+0])),
			max(float32(0), sanitizeF32(img.Pix[off+1])),
			max(float32(0), sanitizeF32(img.Pix[off+2])),
		}
	}
	return render3d.EncodeHDR(w, hdr)
}

// FrameLinear renders the scene into the linear RGBA16Float target and returns both the unclamped scene-referred *LinearImage (preserving values > 1.0) and a tone-mapped 8-bit *image.RGBA preview.
func (s *Session) FrameLinear(cam *scene3d.Camera) (*LinearImage, *image.RGBA, Stats, error) {
	if s.closed {
		return nil, nil, Stats{}, errors.New("render: FrameLinear on a closed session")
	}
	if cam == nil {
		return nil, nil, Stats{}, errors.New("render: nil camera")
	}
	if s.hdrRT == nil {
		return nil, nil, Stats{}, errors.New("render: FrameLinear requires a linear HDR format (hdr or exr)")
	}
	_, preview, st, err := s.Frame16(cam)
	if err != nil && !errors.Is(err, ErrEmptyRender) {
		return nil, nil, Stats{}, err
	}
	rw, rh := s.outW()*s.opts.SS, s.outH()*s.opts.SS
	lin := s.resolveLinear(s.readScratch, rw, rh)
	return lin, preview, st, err
}

// resolveLinear decodes the rw x rh RGBA16Float buffer into unclamped linear float32 RGBA, compositing the linear background when not transparent and box-averaging each SS x SS block in linear space.
func (s *Session) resolveLinear(raw []byte, rw, rh int) *LinearImage {
	skyColor := s.built.Environment.SkyColor
	isColorSky := s.built.Environment.SkyKind == sceneformat.SkyColor
	clearC := rgba8(ClearColor)
	clearR := srgbToLinear(float32(clearC.R) / 255.0)
	clearG := srgbToLinear(float32(clearC.G) / 255.0)
	clearB := srgbToLinear(float32(clearC.B) / 255.0)

	linear := make([][4]float32, rw*rh)
	for i := range rw * rh {
		off := i * 8
		hr := sanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+0:])))
		hg := sanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+2:])))
		hb := sanitizeF32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+4:])))
		ha := clamp01f32(render3d.HalfToFloat32(binary.LittleEndian.Uint16(raw[off+6:])))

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
	}

	w, h, ss := s.outW(), s.outH(), s.opts.SS
	out := NewLinearImage(w, h)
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

func srgbToLinear(c float32) float32 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return float32(math.Pow(float64((c+0.055)/1.055), 2.4))
}

// PanoramaFrameLinear renders six 90-degree linear HDR cube faces through s and resamples them into a W x H equirectangular LinearImage alongside an 8-bit preview.
func (s *Session) PanoramaFrameLinear(cam *scene3d.Camera, outW, outH int) (*LinearImage, *image.RGBA, Stats, error) {
	if s.closed {
		return nil, nil, Stats{}, errors.New("render: PanoramaFrameLinear on a closed session")
	}
	if cam == nil {
		return nil, nil, Stats{}, errors.New("render: nil camera")
	}
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		return nil, nil, Stats{}, errors.New("render: panorama requires a perspective camera")
	}
	start := time.Now()
	faceCams := PanoramaFaceCameras(cam)
	var (
		faces8   [6]*image.RGBA
		facesLin [6]*LinearImage
		totalSt  = Stats{
			Width:            outW,
			Height:           outH,
			SS:               s.opts.SS,
			MSAA:             s.opts.MSAA,
			FXAA:             s.opts.FXAA == FXAAOn,
			FogShadowSamples: s.opts.FogShadowSamples,
		}
		emptyCount int
	)
	for i := range 6 {
		lin, preview, st, err := s.FrameLinear(faceCams[i])
		if errors.Is(err, ErrEmptyRender) {
			emptyCount++
		} else if err != nil {
			return nil, nil, Stats{}, err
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
	preview := ResampleEquirectRGBA(faces8, outW, outH)
	linOut := ResampleEquirectLinear(facesLin, outW, outH)
	totalSt.Elapsed = time.Since(start)
	if emptyCount == 6 {
		return linOut, preview, totalSt, ErrEmptyRender
	}
	return linOut, preview, totalSt, nil
}

// ResampleEquirectLinear resamples six F x F linear HDR cube faces into a W x H equirectangular LinearImage using float32 bilinear sampling.
func ResampleEquirectLinear(faces [6]*LinearImage, w, h int) *LinearImage {
	dst := NewLinearImage(w, h)
	fSize := faces[0].Width
	maxCoord := float32(fSize - 1)
	fSizeF := float32(fSize)
	for y := range h {
		for x := range w {
			dir := EquirectDirection(x, y, w, h)
			fi, u, v := DirectionToCubeFace(dir)
			fx := clampF32(u*fSizeF-0.5, 0, maxCoord)
			fy := clampF32(v*fSizeF-0.5, 0, maxCoord)
			x0 := int(fx)
			y0 := int(fy)
			x1 := min(x0+1, fSize-1)
			y1 := min(y0+1, fSize-1)
			tx := fx - float32(x0)
			ty := fy - float32(y0)
			face := faces[fi]
			i00 := (y0*fSize + x0) * 4
			i10 := (y0*fSize + x1) * 4
			i01 := (y1*fSize + x0) * 4
			i11 := (y1*fSize + x1) * 4
			outOff := (y*w + x) * 4
			for c := range 4 {
				top := face.Pix[i00+c]*(1-tx) + face.Pix[i10+c]*tx
				bot := face.Pix[i01+c]*(1-tx) + face.Pix[i11+c]*tx
				dst.Pix[outOff+c] = top*(1-ty) + bot*ty
			}
		}
	}
	return dst
}

// LinearAccumulator averages N linear HDR frames and their 8-bit previews for sub-frame motion blur.
type LinearAccumulator struct {
	w, h  int
	count int
	sumF  []float64
	sum8  []uint32
}

// NewLinearAccumulator creates an accumulator for w x h linear HDR frames.
func NewLinearAccumulator(w, h int) *LinearAccumulator {
	return &LinearAccumulator{
		w:    w,
		h:    h,
		sumF: make([]float64, w*h*4),
		sum8: make([]uint32, w*h*4),
	}
}

// Add adds one linear sample and its 8-bit preview into the accumulator.
func (a *LinearAccumulator) Add(lin *LinearImage, preview *image.RGBA) {
	a.count++
	for i, v := range lin.Pix {
		a.sumF[i] += float64(v)
	}
	b := preview.Bounds()
	idx := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		off := preview.PixOffset(b.Min.X, y)
		row := preview.Pix[off : off+a.w*4]
		for i := 0; i < len(row); i += 4 {
			a.sum8[idx+0] += uint32(row[i+0])
			a.sum8[idx+1] += uint32(row[i+1])
			a.sum8[idx+2] += uint32(row[i+2])
			a.sum8[idx+3] += uint32(row[i+3])
			idx += 4
		}
	}
}

// Resolve returns the averaged linear HDR image and 8-bit preview.
func (a *LinearAccumulator) Resolve() (*LinearImage, *image.RGBA) {
	n := max(1, a.count)
	inv := 1.0 / float64(n)
	out := NewLinearImage(a.w, a.h)
	for i, v := range a.sumF {
		out.Pix[i] = float32(v * inv)
	}
	n32 := uint32(n)
	half := n32 / 2
	out8 := image.NewRGBA(image.Rect(0, 0, a.w, a.h))
	for i := range a.sum8 {
		out8.Pix[i] = uint8((a.sum8[i] + half) / n32)
	}
	return out, out8
}

// FormatExt returns the canonical file extension (including leading dot) for a -format value.
func FormatExt(format string) string {
	switch format {
	case FormatHDR:
		return ".hdr"
	case FormatEXR:
		return ".exr"
	default:
		return ".png"
	}
}

// ValidateFormat reports whether format is one of png, png16, hdr or exr.
func ValidateFormat(format string) error {
	switch format {
	case FormatPNG, FormatPNG16, FormatHDR, FormatEXR:
		return nil
	default:
		return fmt.Errorf("format must be %q, %q, %q or %q, got %q", FormatPNG, FormatPNG16, FormatHDR, FormatEXR, format)
	}
}
