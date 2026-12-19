package renderpasses

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func uniformLinearEnv(w, h int, r, g, b float32) *LinearImage {
	img := NewLinearImage(w, h)
	for i := range w * h {
		off := i * 4
		img.Pix[off+0] = r
		img.Pix[off+1] = g
		img.Pix[off+2] = b
		img.Pix[off+3] = 1.0
	}
	return img
}

func TestSH9UniformAndDirectional(t *testing.T) {
	// 1. Uniform environment C must yield E(n) = pi * C in every direction,
	// matching render3d.IrradianceSH.Evaluate.
	const cr, cg, cb float32 = 1.5, 0.8, 0.4
	env := uniformLinearEnv(64, 32, cr, cg, cb)

	sh, err := ComputeSH9(env)
	if err != nil {
		t.Fatalf("ComputeSH9(uniform): %v", err)
	}
	sh2, err := ComputeSH9(env)
	if err != nil {
		t.Fatalf("ComputeSH9(uniform) repeat: %v", err)
	}
	if sh != sh2 {
		t.Fatalf("ComputeSH9 is not deterministic")
	}

	// Higher-order L1/L2 coefficients should vanish for a uniform environment (within O(1/H^2) midpoint quadrature).
	for k := 1; k < 9; k++ {
		for c := range 3 {
			if math.Abs(float64(sh[k][c])) > 5e-3 {
				t.Errorf("uniform env sh[%d][%d] = %v, want ~0", k, c, sh[k][c])
			}
		}
	}

	upstreamSH := render3d.IrradianceSH{Coeff: sh}
	dirs := [][3]float64{
		{1, 0, 0}, {-1, 0, 0},
		{0, 1, 0}, {0, -1, 0},
		{0, 0, 1}, {0, 0, -1},
	}
	wantR := float64(cr) * math.Pi
	wantG := float64(cg) * math.Pi
	wantB := float64(cb) * math.Pi
	for _, d := range dirs {
		got := EvaluateSH9(sh, d)
		if math.Abs(float64(got[0])-wantR) > 5e-3 ||
			math.Abs(float64(got[1])-wantG) > 5e-3 ||
			math.Abs(float64(got[2])-wantB) > 5e-3 {
			t.Errorf("EvaluateSH9(%v) = %v, want (~%.4f, ~%.4f, ~%.4f)", d, got, wantR, wantG, wantB)
		}
		up := upstreamSH.Evaluate(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
		for c := range 3 {
			if math.Abs(float64(got[c]-up[c])) > 1e-4 {
				t.Errorf("EvaluateSH9(%v)[%d] = %v, upstream IrradianceSH.Evaluate = %v", d, c, got[c], up[c])
			}
		}
	}

	// 2. Upper-hemisphere-only environment must yield positive Y1,-1 and brighter +Y than -Y.
	hemi := NewLinearImage(64, 32)
	for y := range hemi.Height {
		for x := range hemi.Width {
			off := (y*hemi.Width + x) * 4
			if y < hemi.Height/2 {
				hemi.Pix[off+0] = 2.0
				hemi.Pix[off+1] = 2.0
				hemi.Pix[off+2] = 2.0
			}
			hemi.Pix[off+3] = 1.0
		}
	}
	hemiSH, err := ComputeSH9(hemi)
	if err != nil {
		t.Fatalf("ComputeSH9(hemi): %v", err)
	}
	if hemiSH[1][0] <= 0 {
		t.Errorf("upper hemisphere sh[1] (Y1,-1) = %v, want > 0", hemiSH[1])
	}
	upIrr := EvaluateSH9(hemiSH, [3]float64{0, 1, 0})
	downIrr := EvaluateSH9(hemiSH, [3]float64{0, -1, 0})
	if upIrr[0] <= downIrr[0]*5 {
		t.Errorf("upper hemisphere irradiance +Y=%v should be much larger than -Y=%v", upIrr, downIrr)
	}
}

func TestIBLIrradianceAndPrefilter(t *testing.T) {
	// Uniform energy conservation check across irradiance and GGX prefilter mips.
	const cr, cg, cb float32 = 1.25, 0.75, 0.5
	uni := uniformLinearEnv(32, 16, cr, cg, cb)

	irr, _, err := BakeIrradiance(uni, 32, 16)
	if err != nil {
		t.Fatalf("BakeIrradiance(uniform): %v", err)
	}
	for i := range irr.Width * irr.Height {
		off := i * 4
		if math.Abs(float64(irr.Pix[off+0]-cr)) > 5e-3 ||
			math.Abs(float64(irr.Pix[off+1]-cg)) > 5e-3 ||
			math.Abs(float64(irr.Pix[off+2]-cb)) > 5e-3 {
			t.Fatalf("uniform irradiance pixel %d = (%v,%v,%v), want (%v,%v,%v)",
				i, irr.Pix[off+0], irr.Pix[off+1], irr.Pix[off+2], cr, cg, cb)
		}
	}

	opts := IBLPrefilterOptions{Width: 32, Height: 16, Mips: 4, Samples: 32}
	mips, err := BakePrefilteredEnv(uni, opts)
	if err != nil {
		t.Fatalf("BakePrefilteredEnv(uniform): %v", err)
	}
	if len(mips) != 4 {
		t.Fatalf("len(mips) = %d, want 4", len(mips))
	}
	wantSizes := [][2]int{{32, 16}, {16, 8}, {8, 4}, {4, 2}}
	for i, m := range mips {
		if m.Level != i {
			t.Errorf("mip[%d].Level = %d", i, m.Level)
		}
		wantRough := float64(i) / 3.0
		if math.Abs(m.Roughness-wantRough) > 1e-9 {
			t.Errorf("mip[%d].Roughness = %v, want %v", i, m.Roughness, wantRough)
		}
		if m.Image.Width != wantSizes[i][0] || m.Image.Height != wantSizes[i][1] {
			t.Errorf("mip[%d] size = %dx%d, want %dx%d", i, m.Image.Width, m.Image.Height, wantSizes[i][0], wantSizes[i][1])
		}
		// Spot-check energy conservation on every mip level.
		off := (m.Image.Height/2*m.Image.Width + m.Image.Width/2) * 4
		if math.Abs(float64(m.Image.Pix[off+0]-cr)) > 1e-2 ||
			math.Abs(float64(m.Image.Pix[off+1]-cg)) > 1e-2 ||
			math.Abs(float64(m.Image.Pix[off+2]-cb)) > 1e-2 {
			t.Errorf("mip[%d] center = (%v,%v,%v), want (%v,%v,%v)",
				i, m.Image.Pix[off+0], m.Image.Pix[off+1], m.Image.Pix[off+2], cr, cg, cb)
		}
	}

	// Nishita noon sky: verify HDR peak blurs down across roughness mips and output is bit-exact deterministic.
	skyOpts, err := NishitaPresetOptions(NishitaPresetNoon)
	if err != nil {
		t.Fatalf("NishitaPresetOptions: %v", err)
	}
	sky, err := GenerateNishitaSky(skyOpts, 64, 32)
	if err != nil {
		t.Fatalf("GenerateNishitaSky: %v", err)
	}

	// Verify DecodeHDR round-trip works on encoded Nishita HDR.
	var hdrBuf bytes.Buffer
	if err := EncodeHDR(&hdrBuf, sky.Image); err != nil {
		t.Fatalf("EncodeHDR: %v", err)
	}
	decoded, err := DecodeHDR(&hdrBuf)
	if err != nil {
		t.Fatalf("DecodeHDR: %v", err)
	}
	if decoded.Width != 64 || decoded.Height != 32 {
		t.Fatalf("DecodeHDR size = %dx%d, want 64x32", decoded.Width, decoded.Height)
	}

	skyMips1, err := BakePrefilteredEnv(sky.Image, IBLPrefilterOptions{Width: 64, Height: 32, Mips: 4, Samples: 32})
	if err != nil {
		t.Fatalf("BakePrefilteredEnv(sky) #1: %v", err)
	}
	skyMips2, err := BakePrefilteredEnv(sky.Image, IBLPrefilterOptions{Width: 64, Height: 32, Mips: 4, Samples: 32})
	if err != nil {
		t.Fatalf("BakePrefilteredEnv(sky) #2: %v", err)
	}
	for i := range skyMips1 {
		if PixelHashLinear(skyMips1[i].Image) != PixelHashLinear(skyMips2[i].Image) {
			t.Errorf("mip %d not bit-exact deterministic", i)
		}
	}

	maxLuma := func(img *LinearImage) float32 {
		var m float32
		for i := range img.Width * img.Height {
			off := i * 4
			l := linearLuma32([3]float32{img.Pix[off], img.Pix[off+1], img.Pix[off+2]})
			if l > m {
				m = l
			}
		}
		return m
	}
	if maxLuma(skyMips1[0].Image) <= maxLuma(skyMips1[3].Image) {
		t.Errorf("expected mip 0 peak luminance (%v) > mip 3 peak luminance (%v)",
			maxLuma(skyMips1[0].Image), maxLuma(skyMips1[3].Image))
	}
}

func TestBRDFLUT(t *testing.T) {
	lut1, err := BakeBRDFLUT(64, 64)
	if err != nil {
		t.Fatalf("BakeBRDFLUT #1: %v", err)
	}
	lut2, err := BakeBRDFLUT(64, 64)
	if err != nil {
		t.Fatalf("BakeBRDFLUT #2: %v", err)
	}
	if PixelHashLinear(lut1) != PixelHashLinear(lut2) {
		t.Fatalf("BakeBRDFLUT is not bit-exact deterministic")
	}

	for i := range lut1.Width * lut1.Height {
		off := i * 4
		s, b, z, a := lut1.Pix[off], lut1.Pix[off+1], lut1.Pix[off+2], lut1.Pix[off+3]
		if s < 0 || s > 1 || b < 0 || b > 1 || z != 0 || a != 1 {
			t.Fatalf("pixel %d out of range: (%v,%v,%v,%v)", i, s, b, z, a)
		}
	}

	// Smooth head-on (high NdotV, low roughness): scale ~ 1, bias ~ 0.
	headOn := (0*lut1.Width + (lut1.Width - 1)) * 4
	if lut1.Pix[headOn] < 0.9 || lut1.Pix[headOn+1] > 0.05 {
		t.Errorf("smooth head-on BRDF = (scale=%v, bias=%v), want scale>0.9, bias<0.05",
			lut1.Pix[headOn], lut1.Pix[headOn+1])
	}

	// Smooth grazing (low NdotV, low roughness): Fresnel dominates -> bias > scale, and scale+bias <= 1.
	grazing := (0*lut1.Width + 0) * 4
	if lut1.Pix[grazing+1] <= lut1.Pix[grazing] {
		t.Errorf("smooth grazing BRDF = (scale=%v, bias=%v), want bias > scale",
			lut1.Pix[grazing], lut1.Pix[grazing+1])
	}

	rgba, err := LinearDataToRGBA(lut1)
	if err != nil {
		t.Fatalf("LinearDataToRGBA: %v", err)
	}
	if rgba.Bounds().Dx() != 64 || rgba.Bounds().Dy() != 64 {
		t.Fatalf("LinearDataToRGBA bounds = %v, want 64x64", rgba.Bounds())
	}
}
