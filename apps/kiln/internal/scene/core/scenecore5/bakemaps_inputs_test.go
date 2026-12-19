package scenecore5

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// TestBakeTexSampler checks that a high-poly texture is read through its sampler's address modes and magnification filter, as the renderer reads it, instead of always repeating and blending.
func TestBakeTexSampler(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	sample := func(s render3d.SamplerOptions, u float64) [4]float64 {
		bt, err := NewBakeTex(&scenemodel.Texture{Image: img, Sampler: s})
		if err != nil {
			t.Fatal(err)
		}
		return bt.SampleBilinear(u, 0.5, false)
	}
	linear := func(mode gpu.AddressMode) render3d.SamplerOptions {
		return render3d.SamplerOptions{MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, AddressU: mode, AddressV: mode}
	}
	for _, tc := range []struct {
		name string
		s    render3d.SamplerOptions
		u    float64
		red  float64
	}{
		// Past the right edge: repeating blends back towards the red first texel, clamping holds the blue last one, and mirroring reads the blue one again.
		{"repeat", linear(gpu.AddressRepeat), 1.0, 0.5},
		{"clamp", linear(gpu.AddressClampToEdge), 1.2, 0},
		{"mirror", linear(gpu.AddressMirrorRepeat), 1.2, 0},
		{"mirror back", linear(gpu.AddressMirrorRepeat), 1.75, 1},
		// Nearest reads one texel whole where linear would blend both.
		{"nearest", render3d.SamplerOptions{MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat}, 0.45, 1},
		{"linear", linear(gpu.AddressRepeat), 0.5, 0.5},
	} {
		if got := sample(tc.s, tc.u); math.Abs(got[0]-tc.red) > 1e-9 {
			t.Errorf("%s at u=%g: red %g, want %g", tc.name, tc.u, got[0], tc.red)
		}
	}
}
