package renderpasses

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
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
		out.Pix[off+0] = rendercore.SanitizeF32(p.X)
		out.Pix[off+1] = rendercore.SanitizeF32(p.Y)
		out.Pix[off+2] = rendercore.SanitizeF32(p.Z)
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
			max(float32(0), rendercore.SanitizeF32(img.Pix[off+0])),
			max(float32(0), rendercore.SanitizeF32(img.Pix[off+1])),
			max(float32(0), rendercore.SanitizeF32(img.Pix[off+2])),
		}
	}
	return render3d.EncodeHDR(w, hdr)
}

func SrgbToLinear(c float32) float32 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return float32(math.Pow(float64((c+0.055)/1.055), 2.4))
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
	case rendercore.FormatHDR:
		return ".hdr"
	case rendercore.FormatEXR:
		return ".exr"
	default:
		return ".png"
	}
}

// ValidateFormat reports whether format is one of png, png16, hdr or exr.
func ValidateFormat(format string) error {
	switch format {
	case rendercore.FormatPNG, rendercore.FormatPNG16, rendercore.FormatHDR, rendercore.FormatEXR:
		return nil
	default:
		return fmt.Errorf("format must be %q, %q, %q or %q, got %q", rendercore.FormatPNG, rendercore.FormatPNG16, rendercore.FormatHDR, rendercore.FormatEXR, format)
	}
}
