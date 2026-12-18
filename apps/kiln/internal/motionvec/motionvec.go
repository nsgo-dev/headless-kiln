// Package motionvec encodes per-frame screen-space motion into the motion-vector sheets Kiln writes beside flipbooks, so an engine material (Niagara, VFX Graph) can blend between frames. Every command that writes one, kiln smokesim, kiln sprite and kiln texmotionvec, encodes through Encode, so one material reads them all.
package motionvec

import (
	"image"
	"math"
)

// DefaultRange is the range kiln smokesim encodes with unless told otherwise.
const DefaultRange = 0.1

// Encode maps a frame's offset to the next frame, du right and dv down as fractions of the frame's width and height, to the R and G bytes of a sheet encoding offsets up to rng: 0.5 + offset / (2 * rng), clamped to [0, 1].
func Encode(du, dv, rng float64) (r, g uint8) {
	return toByte(0.5 + du/(2*rng)), toByte(0.5 + dv/(2*rng))
}

// Decode is the offset right and down, as fractions of the frame, that Encode wrote as r and g.
func Decode(r, g uint8, rng float64) (du, dv float64) {
	return (float64(r)/255 - 0.5) * 2 * rng, (float64(g)/255 - 0.5) * 2 * rng
}

func toByte(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * 255)) }

// AutoRange is the smallest range, rounded up to a multiple of 1e-4, that encodes an offset of most without clamping; DefaultRange when nothing moves.
func AutoRange(most float64) float64 {
	if !(most > 0) || math.IsInf(most, 0) {
		return DefaultRange
	}
	return math.Ceil(most*1e4-1e-9) / 1e4
}

// Field is the motion of every pixel of a w x h frame to the next frame, in pixels right and down.
type Field struct {
	W, H int
	U, V []float32
}

// NewField returns a still field of a w x h frame.
func NewField(w, h int) *Field {
	return &Field{W: w, H: h, U: make([]float32, w*h), V: make([]float32, w*h)}
}

// MaxOffset is the largest offset of f along either axis, as a fraction of the frame's side along that axis.
func (f *Field) MaxOffset() float64 {
	most := 0.0
	for i := range f.U {
		most = max(most, math.Abs(float64(f.U[i]))/float64(f.W), math.Abs(float64(f.V[i]))/float64(f.H))
	}
	return most
}

// Draw encodes f with range rng into dst at (x, y): R and G as Encode, B 0 and A 255.
func (f *Field) Draw(dst *image.RGBA, x, y int, rng float64) {
	for py := range f.H {
		for px := range f.W {
			i := py*f.W + px
			off := dst.PixOffset(x+px, y+py)
			dst.Pix[off], dst.Pix[off+1] = Encode(float64(f.U[i])/float64(f.W), float64(f.V[i])/float64(f.H), rng)
			dst.Pix[off+2], dst.Pix[off+3] = 0, 255
		}
	}
}

// Still returns an r-sized sheet encoding no motion anywhere, which Draw then fills frame by frame.
func Still(r image.Rectangle) *image.RGBA {
	img := image.NewRGBA(r)
	z, _ := Encode(0, 0, 1)
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = z, z, 0, 255
	}
	return img
}
