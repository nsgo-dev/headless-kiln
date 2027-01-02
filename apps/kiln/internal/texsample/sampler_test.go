package texsample

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
)

func TestBilinearMatchesFourTexels(t *testing.T) {
	modes := []gpu.AddressMode{gpu.AddressRepeat, gpu.AddressMirrorRepeat, gpu.AddressClampToEdge}
	coords := []float64{-12.375, -1, -.625, -.001, 0, .125, .3, .5, .999, 1, 1.25, 5.75}
	for _, size := range []image.Point{{1, 1}, {1, 7}, {4, 1}, {3, 5}, {8, 8}} {
		img := image.NewNRGBA(image.Rectangle{Max: size})
		for i := range img.Pix {
			img.Pix[i] = byte(i*73 + 19)
		}
		for _, x := range modes {
			for _, y := range modes {
				s := FromImage(img, x, y, false)
				for _, srgb := range []bool{false, true} {
					for _, u := range coords {
						for _, v := range coords {
							got, want := s.Sample(u, v, srgb), fourTexels(s, u, v, srgb)
							if got != want {
								t.Fatalf("%v modes %v/%v at %g,%g sRGB=%v: got %v want %v", size, x, y, u, v, srgb, got, want)
							}
						}
					}
				}
			}
		}
	}
}

// Resolve each tap independently, including when two taps straddle a wrapping seam.
func fourTexels(s *Sampler, u, v float64, srgb bool) [4]float64 {
	axis := func(t float64, n int, mode gpu.AddressMode) (int, int, float64) {
		if mode == gpu.AddressRepeat {
			t -= math.Floor(t)
		}
		p := t*float64(n) - .5
		i := int(math.Floor(p))
		return texelIndex(i, n, mode), texelIndex(i+1, n, mode), p - float64(i)
	}
	x0, x1, tx := axis(u, s.Width, s.addrU)
	y0, y1, ty := axis(v, s.Height, s.addrV)
	a, b := s.read(x0, y0, srgb), s.read(x1, y0, srgb)
	c, d := s.read(x0, y1, srgb), s.read(x1, y1, srgb)
	var out [4]float64
	for i := range out {
		out[i] = (1-tx)*(1-ty)*a[i] + tx*(1-ty)*b[i] + (1-tx)*ty*c[i] + tx*ty*d[i]
	}
	return out
}

// anyImage hides what kind of image it holds.
type anyImage struct{ image.Image }

// An *image.RGBA is read texel by texel as any other image is, whatever its bounds, its stride and its alpha.
func TestFromImageReadsRGBAAsAnyImage(t *testing.T) {
	whole := image.NewRGBA(image.Rect(-3, -2, 61, 70))
	for i := 0; i < len(whole.Pix); i += 4 {
		a := i / 4 % 256
		whole.Pix[i], whole.Pix[i+1], whole.Pix[i+2], whole.Pix[i+3] = byte(i*7%(a+1)), byte(i*13%(a+1)), byte(a), byte(a)
	}
	for _, img := range []image.Image{whole, whole.SubImage(image.Rect(5, 1, 40, 66))} {
		got := FromImage(img, gpu.AddressRepeat, gpu.AddressRepeat, false)
		want := FromImage(anyImage{img}, gpu.AddressRepeat, gpu.AddressRepeat, false)
		if got.Width != want.Width || got.Height != want.Height || !bytes.Equal(got.Pixels, want.Pixels) {
			t.Errorf("%v: the texels of an *image.RGBA differ from those of the same image read through its interface", img.Bounds())
		}
	}
}
