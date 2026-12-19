package motionvec

import (
	"bytes"
	"image"
	"math"
	"testing"
)

// blob draws a soft, textured disc of radius r centred at (cx, cy) into a w x h frame, premultiplied.
func blob(w, h int, cx, cy, r float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			a := min(max(r-math.Hypot(dx, dy)+0.5, 0), 1)
			if a == 0 {
				continue
			}
			t := 0.5 + 0.25*math.Sin(dx*0.9)*math.Cos(dy*0.7) + 0.2*math.Sin((dx+dy)*0.35)
			off := img.PixOffset(x, y)
			img.Pix[off] = uint8(math.Round(255 * a * t))
			img.Pix[off+1] = uint8(math.Round(255 * a * (1 - t)))
			img.Pix[off+2] = uint8(math.Round(255 * a * 0.5))
			img.Pix[off+3] = uint8(math.Round(255 * a))
		}
	}
	return img
}

func TestEncodeMatchesSmokesim(t *testing.T) {
	// kiln smokesim's encoding before it called Encode: toByte(0.5 + offset/(2*range)).
	legacy := func(d, rng float64) uint8 { return uint8(math.Round(min(max(0.5+d/(2*rng), 0), 1) * 255)) }
	for _, rng := range []float64{0.05, 0.1, 0.37} {
		for d := -0.5; d <= 0.5; d += 0.0037 {
			r, g := Encode(d, -d, rng)
			if r != legacy(d, rng) || g != legacy(-d, rng) {
				t.Fatalf("Encode(%v, %v, %v) = %d, %d; smokesim writes %d, %d", d, -d, rng, r, g, legacy(d, rng), legacy(-d, rng))
			}
			if du, _ := Decode(r, g, rng); math.Abs(du-min(max(d, -rng), rng)) > rng/255+1e-12 {
				t.Fatalf("Decode(Encode(%v)) = %v", d, du)
			}
		}
	}
	if r, g := Encode(0, 0, 0.1); r != 128 || g != 128 {
		t.Fatalf("no motion encodes as %d, %d, want 128, 128", r, g)
	}
	if got := AutoRange(0.12341); got != 0.1235 {
		t.Fatalf("AutoRange(0.12341) = %v", got)
	}
	if got := AutoRange(0); got != DefaultRange {
		t.Fatalf("AutoRange(0) = %v", got)
	}
}

func TestFlowTranslation(t *testing.T) {
	const w, h = 64, 48
	for _, mv := range [][2]float64{{3, 0}, {2.5, -1.5}, {-6, 4}} {
		a, b := blob(w, h, 30, 24, 12), blob(w, h, 30+mv[0], 24+mv[1], 12)
		f := Flow(a, b, a.Rect, b.Rect)
		n := 0
		for y := range h {
			for x := range w {
				// The disc's interior in frame a, away from its rim.
				if math.Hypot(float64(x)+0.5-30, float64(y)+0.5-24) > 9 {
					continue
				}
				i := y*w + x
				if math.Abs(float64(f.U[i])-mv[0]) > 0.5 || math.Abs(float64(f.V[i])-mv[1]) > 0.5 {
					t.Fatalf("motion %v: pixel %d,%d moves %v,%v", mv, x, y, f.U[i], f.V[i])
				}
				n++
			}
		}
		if n == 0 {
			t.Fatal("no interior pixels")
		}
	}
}

func TestFlowStill(t *testing.T) {
	a := blob(40, 40, 20, 20, 10)
	f := Flow(a, a, a.Rect, a.Rect)
	img := Still(image.Rect(0, 0, 40, 40))
	f.Draw(img, 0, 0, AutoRange(f.MaxOffset()))
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 128 || img.Pix[i+1] != 128 || img.Pix[i+2] != 0 || img.Pix[i+3] != 255 {
			t.Fatalf("pixel %d encodes %v, want no motion", i/4, img.Pix[i:i+4])
		}
	}
}

// psnr is the peak signal-to-noise ratio of b against a over every channel, in dB.
func psnr(a, b *image.RGBA) float64 {
	se := 0.0
	for i := range a.Pix {
		d := float64(a.Pix[i]) - float64(b.Pix[i])
		se += d * d
	}
	if se == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/(se/float64(len(a.Pix))))
}

// warp moves frame a by its encoded motion sheet mv: each pixel of the result samples a where its motion came from.
func warp(a, mv *image.RGBA, rng float64) *image.RGBA {
	w, h := a.Rect.Dx(), a.Rect.Dy()
	p := planeOf(a, a.Rect)
	out := image.NewRGBA(a.Rect)
	for y := range h {
		for x := range w {
			off := mv.PixOffset(x, y)
			du, dv := Decode(mv.Pix[off], mv.Pix[off+1], rng)
			sx, sy := float64(x)-du*float64(w), float64(y)-dv*float64(h)
			for k := range 4 {
				out.Pix[out.PixOffset(x, y)+k] = toByte(p.sample(k, sx, sy))
			}
		}
	}
	return out
}

func TestFlowWarpReproducesNextFrame(t *testing.T) {
	const w, h = 64, 64
	a, b := blob(w, h, 28, 30, 14), blob(w, h, 32.5, 27, 14)
	f := Flow(a, b, a.Rect, b.Rect)
	rng := AutoRange(f.MaxOffset())
	mv := Still(a.Rect)
	f.Draw(mv, 0, 0, rng)
	got, still := psnr(b, warp(a, mv, rng)), psnr(b, a)
	t.Logf("warped %.2f dB, unwarped %.2f dB", got, still)
	if got < 30 || got < still+10 {
		t.Fatalf("warped frame PSNR %.2f dB (unwarped %.2f dB), want at least 30 and 10 above unwarped", got, still)
	}
	again := Still(a.Rect)
	Flow(a, b, a.Rect, b.Rect).Draw(again, 0, 0, rng)
	if !bytes.Equal(mv.Pix, again.Pix) {
		t.Fatal("Flow is not deterministic")
	}
}
