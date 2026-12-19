package sceneproject

import (
	"math"
	"testing"
)

// TestDelightBaseRemovesLighting shades two flat-coloured regions by a light from above and ambient occlusion, as a generator bakes them: delighting finds the light's direction, brings each region back to one colour at its lit brightness, and keeps each region's hue.
func TestDelightBaseRemovesLighting(t *testing.T) {
	albedo := [2][3]float64{{0.6, 0.4, 0.3}, {0.25, 0.4, 0.6}}
	const n = 4000
	base := make([]float32, 3*n)
	tex := make([]DelightTexel, n)
	for o := range n {
		// Normals over the sphere, occlusion varying apart from them.
		z := 1 - 2*(float64(o)+0.5)/n
		r := math.Sqrt(1 - z*z)
		ph := float64(o) * 2.399963
		nn := [3]float64{r * math.Cos(ph), z, r * math.Sin(ph)}
		ao := 0.6 + 0.4*math.Abs(math.Sin(float64(o)*0.37))
		reg := int32(o % 2)
		s := math.Exp(0.35*nn[1] + 0.5*(ao-1))
		for ch := range 3 {
			base[3*o+ch] = float32(albedo[reg][ch] * s)
		}
		tex[o] = DelightTexel{N: [3]float32{float32(nn[0]), float32(nn[1]), float32(nn[2])}, Ao: float32(ao), Region: reg}
	}
	rep := DelightBase(base, tex, 1)
	if rep.Light[1] < 0.98 || rep.Explained < 0.95 || math.Abs(rep.Occlusion-0.5) > 0.05 || math.Abs(rep.Directional-0.7) > 0.05 {
		t.Fatalf("report %+v, want a light from +Y swinging 0.7, occlusion 0.5, explaining nearly all", rep)
	}
	for reg := range int32(2) {
		lo, hi := math.Inf(1), math.Inf(-1)
		for o := range n {
			if tex[o].Region != reg {
				continue
			}
			lo, hi = min(lo, float64(base[3*o])), max(hi, float64(base[3*o]))
			if ratio := float64(base[3*o+2]) / float64(base[3*o]); math.Abs(ratio-albedo[reg][2]/albedo[reg][0]) > 1e-3 {
				t.Fatalf("region %d texel %d changed hue", reg, o)
			}
		}
		// Every texel of the region now has the region's red at the median facing, unoccluded: the normals spread evenly over the sphere, so the albedo itself.
		want := albedo[reg][0]
		if math.Abs(lo-want) > 0.02*want || math.Abs(hi-want) > 0.02*want {
			t.Errorf("region %d red spans %.3f..%.3f, want %.3f", reg, lo, hi, want)
		}
	}
}

// TestDelightRegionsDoNotFollowShading runs delighting end to end on one flat material shaded from above, with painted detail: delightRegionsOf must not split the material into lightness bands, whose per-region constants would absorb the lighting, so the fit recovers the light's full swing and the texels' spread falls to the painted detail's own.
func TestDelightRegionsDoNotFollowShading(t *testing.T) {
	albedo := [3]float64{0.55, 0.35, 0.3}
	const n = 6000
	base := make([]float32, 3*n)
	nrm := make([][3]float64, n)
	for o := range n {
		z := 1 - 2*(float64(o)+0.5)/n
		r := math.Sqrt(1 - z*z)
		ph := float64(o) * 2.399963
		nrm[o] = [3]float64{r * math.Cos(ph), z, r * math.Sin(ph)}
		detail := 0.12 * math.Sin(float64(o)*1.731)
		s := math.Exp(0.35*nrm[o][1] + detail)
		for ch := range 3 {
			base[3*o+ch] = float32(albedo[ch] * s)
		}
	}
	spread := func() float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for o := range n {
			lo, hi = min(lo, float64(base[3*o])), max(hi, float64(base[3*o]))
		}
		return hi / lo
	}
	before := spread()
	regions := DelightRegionsOf(base, make([]int8, n))
	tex := make([]DelightTexel, n)
	for o := range n {
		tex[o] = DelightTexel{N: [3]float32{float32(nrm[o][0]), float32(nrm[o][1]), float32(nrm[o][2])}, Ao: 1, Region: regions[o]}
	}
	rep := DelightBase(base, tex, 1)
	if math.Abs(rep.Directional-0.7) > 0.07 || rep.Explained < 0.8 || rep.Light[1] < 0.98 {
		t.Fatalf("report %+v over %d regions, want a light from +Y swinging 0.7 that explains most of the variance", rep, rep.Regions)
	}
	if after := spread(); after > 1.4 {
		t.Errorf("texel spread %.2fx -> %.2fx, want near the painted detail's 1.27x", before, after)
	}
}

// TestDelightRegionsKeepMaterialsApart keeps black and white apart, and two hues, while joining each one's shading.
func TestDelightRegionsKeepMaterialsApart(t *testing.T) {
	mats := [][3]float64{{0.02, 0.02, 0.02}, {0.8, 0.8, 0.8}, {0.6, 0.15, 0.1}, {0.1, 0.2, 0.6}}
	const per = 1000
	base := make([]float32, 3*per*len(mats))
	for m, c := range mats {
		for i := range per {
			s := math.Exp(0.6 * (float64(i)/per - 0.5))
			o := m*per + i
			for ch := range 3 {
				base[3*o+ch] = float32(c[ch] * s)
			}
		}
	}
	regions := DelightRegionsOf(base, make([]int8, per*len(mats)))
	for m := range mats {
		r := regions[m*per]
		for i := range per {
			if regions[m*per+i] != r {
				t.Fatalf("material %d's shading splits into regions %d and %d", m, r, regions[m*per+i])
			}
		}
		for m2 := range m {
			if regions[m2*per] == r {
				t.Errorf("materials %d and %d share region %d", m2, m, r)
			}
		}
	}
}

// TestDelightBaseStrength scales the correction: half strength lands between the shaded input and the full correction, and 0 changes nothing.
func TestDelightBaseStrength(t *testing.T) {
	mk := func() ([]float32, []DelightTexel) {
		const n = 800
		base := make([]float32, 3*n)
		tex := make([]DelightTexel, n)
		for o := range n {
			y := 1 - 2*(float64(o)+0.5)/n
			s := float32(math.Exp(0.4 * y))
			base[3*o], base[3*o+1], base[3*o+2] = 0.4*s, 0.4*s, 0.4*s
			tex[o] = DelightTexel{N: [3]float32{float32(math.Sqrt(1 - y*y)), float32(y), 0}, Ao: 1}
		}
		return base, tex
	}
	at := func(strength float64) float32 {
		base, tex := mk()
		DelightBase(base, tex, strength)
		return base[3*799] // the texel facing down, darkest
	}
	orig, _ := mk()
	none, half, full := at(0), at(0.5), at(1)
	if none != orig[3*799] {
		t.Errorf("strength 0 changed %v to %v", orig[3*799], none)
	}
	if !(half > none && half < full) {
		t.Errorf("half %.3f not between %.3f and %.3f", half, none, full)
	}
}

// TestMatchFillMovesRegionsToViews shifts a fill region to the views' mean colour where they paint it, everywhere in the region, and leaves a region the views never paint.
func TestMatchFillMovesRegionsToViews(t *testing.T) {
	const n = 2000
	fill := make([]float32, 3*n)
	view := make([]float32, 3*n)
	wsum := make([]float32, n)
	regions := make([]int32, n)
	for o := range n {
		regions[o] = int32(o % 2)
		fill[3*o], fill[3*o+1], fill[3*o+2] = 0.2, 0.3, 0.6
		if o < n/2 {
			// The views paint the first half: region 0 a lighter blue, region 1 not at all.
			if regions[o] == 0 {
				view[3*o], view[3*o+1], view[3*o+2] = 0.3, 0.45, 0.8
				wsum[o] = 1
			}
		}
	}
	if moved := MatchFill(fill, view, wsum, regions, 0.15); moved != 1 {
		t.Fatalf("moved %d regions, want 1", moved)
	}
	for o := range n {
		c := [3]float32{fill[3*o], fill[3*o+1], fill[3*o+2]}
		if regions[o] == 0 {
			if math.Abs(float64(c[2])-0.8) > 0.01 || math.Abs(float64(c[0])-0.3) > 0.01 {
				t.Fatalf("region 0 texel %d is %v, want the views' 0.3, 0.45, 0.8", o, c)
			}
		} else if c != [3]float32{0.2, 0.3, 0.6} {
			t.Fatalf("region 1 texel %d changed to %v", o, c)
		}
	}
}
