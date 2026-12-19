package renderanime

import (
	"image"
	"math"
	"time"
)

// Motion blur limits.
const (
	MaxMotionBlurSamples = 64
	DefaultShutter       = 0.5
)

// SubFrameTimes returns the samples sub-frame timestamps centered on frameTime for a frame interval 1s/fps and shutter fraction in (0, 1].
// Each offset is computed directly from k without accumulation. Without loop, times are clamped to [0, length]; with loop (and length > 0), times wrap modulo length into [0, length).
func SubFrameTimes(frameTime, length time.Duration, fps, samples int, shutter float64, loop bool) []time.Duration {
	if samples <= 1 {
		return []time.Duration{clampOrWrapTime(frameTime, length, loop)}
	}
	d := float64(time.Second) / float64(fps)
	out := make([]time.Duration, samples)
	for k := range samples {
		frac := (float64(k)+0.5)/float64(samples) - 0.5
		offset := time.Duration(math.Round(shutter * d * frac))
		out[k] = clampOrWrapTime(frameTime+offset, length, loop)
	}
	return out
}

func clampOrWrapTime(t, length time.Duration, loop bool) time.Duration {
	if length <= 0 {
		return 0
	}
	if loop {
		t %= length
		if t < 0 {
			t += length
		}
		return t
	}
	if t < 0 {
		return 0
	}
	if t > length {
		return length
	}
	return t
}

// Accumulator averages N rendered frames in integer arithmetic with round-to-nearest, copying each sample immediately so callers can reuse the software GPU surface buffer.
type Accumulator struct {
	w, h  int
	is16  bool
	count int
	sum8  []uint32
	sum16 []uint64
}

// NewAccumulator creates a frame accumulator for w x h frames (8-bit RGBA, plus 16-bit RGBA64 when is16 is true).
func NewAccumulator(w, h int, is16 bool) *Accumulator {
	a := &Accumulator{w: w, h: h, is16: is16, sum8: make([]uint32, w*h*4)}
	if is16 {
		a.sum16 = make([]uint64, w*h*4)
	}
	return a
}

// Add adds one rendered sample (img is *image.RGBA or *image.RGBA64, preview is *image.RGBA) into the accumulator.
func (a *Accumulator) Add(img image.Image, preview *image.RGBA) {
	a.count++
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
	if a.is16 {
		img16 := img.(*image.RGBA64)
		b16 := img16.Bounds()
		idx16 := 0
		for y := b16.Min.Y; y < b16.Max.Y; y++ {
			off := img16.PixOffset(b16.Min.X, y)
			row := img16.Pix[off : off+a.w*8]
			for i := 0; i < len(row); i += 8 {
				a.sum16[idx16+0] += uint64(row[i+0])<<8 | uint64(row[i+1])
				a.sum16[idx16+1] += uint64(row[i+2])<<8 | uint64(row[i+3])
				a.sum16[idx16+2] += uint64(row[i+4])<<8 | uint64(row[i+5])
				a.sum16[idx16+3] += uint64(row[i+6])<<8 | uint64(row[i+7])
				idx16 += 4
			}
		}
	}
}

// Resolve divides the accumulated sums by the number of added samples with round-to-nearest integer rounding.
func (a *Accumulator) Resolve() (image.Image, *image.RGBA) {
	n := uint32(max(1, a.count))
	half := n / 2
	out8 := image.NewRGBA(image.Rect(0, 0, a.w, a.h))
	for i := range a.sum8 {
		out8.Pix[i] = uint8((a.sum8[i] + half) / n)
	}
	if !a.is16 {
		return out8, out8
	}
	n64 := uint64(n)
	half64 := n64 / 2
	out16 := image.NewRGBA64(image.Rect(0, 0, a.w, a.h))
	for i := range a.sum16 {
		v := uint16((a.sum16[i] + half64) / n64)
		out16.Pix[2*i] = uint8(v >> 8)
		out16.Pix[2*i+1] = uint8(v)
	}
	return out16, out8
}
