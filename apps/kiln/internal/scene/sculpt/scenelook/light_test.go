package scenelook

import (
	"math"
	"slices"
	"testing"
)

// onFigure evaluates the surface without its coats on open walls of the parts of a figure 1.5 m high, as a 2048 map of it holds them, in patches as wide as a fortieth of it. It returns the mean colour as a map stores it, or unclipped, and how far the patches' brightness strays from it, as a share of it.
func onFigure(name string, base RGB, vary float64, clip bool) (mean RGB, blotch float64) {
	l := NewLook(Named(name), 1, vary, nil, 7)
	l.Coats = nil
	l.Fit(1.5, 0.22)
	const patches, side = 300, 12
	var lumas []float64
	for i := range patches {
		at := func(k uint64) float64 { return unit01(hash3(int64(i), int64(k), 0, 99)) }
		o := [3]float64{0.11, 0.16*at(1) - 0.08, 0.3 * at(2)}
		if !l.Kind.Grain {
			o = [3]float64{3 * at(0), 3 * at(1), 3 * at(2)}
		}
		var sum RGB
		for j := range side * side {
			in := Point{P: [3]float64{o[0], o[1] + float64(j%side)*0.0375/side, o[2] + float64(j/side)*0.0375/side}, Side: [3]float64{1, 0, 0}, Open: 1, Low: -1, Along: at(3), Member: 2*at(4) - 1, Base: base, Rough: l.Kind.Roughness, Metal: l.Kind.Metallic, Texel: 1.5 / 700}
			c := l.eval(&in, false).Color
			for a := range sum {
				if clip {
					c[a] = min(1, c[a])
				}
				sum[a] += c[a] / (side * side)
			}
		}
		for a := range mean {
			mean[a] += sum[a] / patches
		}
		lumas = append(lumas, sum.luma())
	}
	for _, y := range lumas {
		blotch += (y - mean.luma()) * (y - mean.luma()) / patches
	}
	return mean, math.Sqrt(blotch) / mean.luma()
}

// TestLightSurfacesStayLight checks that on white and pastels every surface keeps the colour it is given as its mean and shows no blotches as wide as a hand, cloth least of all, while dark and saturated colours are drawn as ever.
func TestLightSurfacesStayLight(t *testing.T) {
	for name, c := range calms {
		if Named(name) == nil {
			t.Fatalf("no surface %q", name)
		}
		off, most := 0.06, 0.09
		if name == "cloth" {
			off, most = 0.02, 0.02
		}
		if name == paintedMetal {
			// Its chips are bare steel on any colour.
			off, most = 0.06, 0.12
		}
		for _, base := range []RGB{{0.965, 0.965, 0.956}, {0.905, 0.539, 0.631}, {0.503, 0.687, 0.871}} {
			for _, vary := range slices.Compact([]float64{0, Named(name).Vary}) {
				mean, blotch := onFigure(name, base, vary, true)
				for a := range mean {
					if math.Abs(mean[a]/base[a]-1) > off {
						t.Errorf("%s on %.2f, variation %.1f: the mean is %.3f %.3f %.3f of the colour, which may be off by %.2f", name, base, vary, mean[0]/base[0], mean[1]/base[1], mean[2]/base[2], off)
						break
					}
				}
				// Each part's own tint adds a little.
				if most := most + min(vary, 0.01); blotch > most {
					t.Errorf("%s on %.2f, variation %.1f: patches stray by %.3f of the colour, more than %.2f", name, base, vary, blotch, most)
				}
			}
		}
		if c.keep <= 0 || c.keep >= 1 {
			t.Errorf("%s keeps %v of its contrast on white", name, c.keep)
		}
	}
	for _, c := range []RGB{{0.25, 0.25, 0.22}, {1, 0.62, 0.04}, {0.02, 0.03, 0.07}, {0.366, 0.376, 0.392}, {0.57, 0.32, 0.21}} {
		if Lightness(c) != 0 || Darken(c) != 1 {
			t.Errorf("%v counts as light", c)
		}
	}
	if Lightness(RGB{0.9, 0.9, 0.9}) != 1 {
		t.Error("white is not light")
	}
}
