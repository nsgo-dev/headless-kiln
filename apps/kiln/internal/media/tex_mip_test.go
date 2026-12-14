package media

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func tmipMakeCheckerboard(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x+y)%2 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	return img
}

func TestTexMipChainDimensionsAndDeterminism(t *testing.T) {
	src := tmipMakeCheckerboard(16, 16)
	opts := DefaultTexMipOptions()

	mips1, rep1, err := TexMip(src, opts)
	if err != nil {
		t.Fatalf("TexMip failed: %v", err)
	}
	mips2, rep2, err := TexMip(src, opts)
	if err != nil {
		t.Fatalf("TexMip second run failed: %v", err)
	}

	wantDims := [][2]int{{16, 16}, {8, 8}, {4, 4}, {2, 2}, {1, 1}}
	if len(mips1) != len(wantDims) || rep1.LevelCount != len(wantDims) {
		t.Fatalf("got %d levels (report %d), want %d", len(mips1), rep1.LevelCount, len(wantDims))
	}
	for i, wd := range wantDims {
		b := mips1[i].Bounds()
		if b.Dx() != wd[0] || b.Dy() != wd[1] {
			t.Fatalf("level %d bounds %dx%d, want %dx%d", i, b.Dx(), b.Dy(), wd[0], wd[1])
		}
		if rep1.Levels[i].Level != i || rep1.Levels[i].Width != wd[0] || rep1.Levels[i].Height != wd[1] {
			t.Fatalf("level %d report mismatch: %+v", i, rep1.Levels[i])
		}
		if !bytes.Equal(mips1[i].Pix, mips2[i].Pix) {
			t.Fatalf("level %d output not deterministic", i)
		}
	}
	if rep1.SrcWidth != 16 || rep1.SrcHeight != 16 || rep1.Filter != "box" || !rep1.SRGB || rep1.NormalMap {
		t.Fatalf("unexpected report header: %+v", rep1)
	}
	if rep2.LevelCount != rep1.LevelCount {
		t.Fatalf("report level counts differ")
	}
}

func TestTexMipSRGBVsLinearCheckerboard(t *testing.T) {
	src := tmipMakeCheckerboard(16, 16)

	srgbOpts := DefaultTexMipOptions()
	srgbOpts.SRGB = true
	srgbMips, _, err := TexMip(src, srgbOpts)
	if err != nil {
		t.Fatalf("TexMip sRGB failed: %v", err)
	}

	linOpts := DefaultTexMipOptions()
	linOpts.SRGB = false
	linMips, _, err := TexMip(src, linOpts)
	if err != nil {
		t.Fatalf("TexMip linear failed: %v", err)
	}

	// Level 1 (8x8) of a 50/50 black-white checkerboard:
	// sRGB-aware: linear 0.5 -> sRGB ~0.735 -> ~187..188.
	// Non-sRGB:   naive 0.5  -> ~127..128.
	pSRGB := srgbMips[1].NRGBAAt(0, 0)
	pLin := linMips[1].NRGBAAt(0, 0)

	if pSRGB.R < 186 || pSRGB.R > 189 {
		t.Fatalf("sRGB level 1 pixel R=%d, want ~187-188", pSRGB.R)
	}
	if pLin.R < 127 || pLin.R > 128 {
		t.Fatalf("linear level 1 pixel R=%d, want ~127-128", pLin.R)
	}
	if pSRGB.R != pSRGB.G || pSRGB.R != pSRGB.B || pSRGB.A != 255 {
		t.Fatalf("unexpected sRGB level 1 pixel: %+v", pSRGB)
	}
}

func TestTexMipNormalMapRenormalization(t *testing.T) {
	// Alternating tilted normals (+X/+Z and -X/+Z) so raw linear average has length < 1
	// and renormalization must restore every downsampled pixel to unit length.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	nLeft := [3]float64{-0.8, 0.2, math.Sqrt(1.0 - 0.64 - 0.04)}
	nRight := [3]float64{0.8, -0.2, math.Sqrt(1.0 - 0.64 - 0.04)}
	enc := func(n [3]float64) color.NRGBA {
		return color.NRGBA{
			R: uint8(math.Round((n[0]*0.5 + 0.5) * 255.0)),
			G: uint8(math.Round((n[1]*0.5 + 0.5) * 255.0)),
			B: uint8(math.Round((n[2]*0.5 + 0.5) * 255.0)),
			A: 255,
		}
	}
	cL, cR := enc(nLeft), enc(nRight)
	for y := range 16 {
		for x := range 16 {
			if (x+y)%2 == 0 {
				src.SetNRGBA(x, y, cL)
			} else {
				src.SetNRGBA(x, y, cR)
			}
		}
	}

	opts := DefaultTexMipOptions()
	opts.NormalMap = true
	opts.SRGB = true // must be ignored when NormalMap is true
	mips, rep, err := TexMip(src, opts)
	if err != nil {
		t.Fatalf("TexMip normal map failed: %v", err)
	}
	if !rep.NormalMap || rep.SRGB {
		t.Fatalf("expected NormalMap=true and SRGB=false in report, got %+v", rep)
	}

	for lvl := 1; lvl < len(mips); lvl++ {
		b := mips[lvl].Bounds()
		for y := range b.Dy() {
			for x := range b.Dx() {
				p := mips[lvl].NRGBAAt(x, y)
				nx := (float64(p.R)/255.0)*2.0 - 1.0
				ny := (float64(p.G)/255.0)*2.0 - 1.0
				nz := (float64(p.B)/255.0)*2.0 - 1.0
				length := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if math.Abs(length-1.0) > 0.03 {
					t.Fatalf("level %d (%d,%d) normal (%0.3f,%0.3f,%0.3f) has length %0.4f, want ~1.0", lvl, x, y, nx, ny, nz, length)
				}
			}
		}
	}
}

func TestTexMipAlphaCutoutPreservation(t *testing.T) {
	// Create a 64x64 foliage-like alpha mask with varied soft-edged leaves so
	// downsampling creates a distribution of intermediate alpha values.
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	leaves := [][3]float64{
		{14, 14, 10}, {34, 12, 8}, {50, 20, 9},
		{20, 36, 11}, {44, 42, 10}, {16, 54, 7}, {52, 54, 6},
	}
	for y := range 64 {
		for x := range 64 {
			var a uint8
			for _, lf := range leaves {
				dx := float64(x) + 0.5 - lf[0]
				dy := float64(y) + 0.5 - lf[1]
				dist := math.Sqrt(dx*dx + dy*dy)
				if dist <= lf[2] {
					a = 255
					break
				}
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 60, G: 180, B: 70, A: a})
		}
	}

	opts := DefaultTexMipOptions()
	opts.AlphaCutout = 0.5
	opts.MinSize = 4
	_, rep, err := TexMip(src, opts)
	if err != nil {
		t.Fatalf("TexMip alpha cutout failed: %v", err)
	}

	baseCov := rep.Levels[0].AlphaCoverage
	if baseCov <= 0.25 || baseCov >= 0.75 {
		t.Fatalf("unexpected base coverage %.3f", baseCov)
	}
	for i := 1; i < len(rep.Levels); i++ {
		cov := rep.Levels[i].AlphaCoverage
		if math.Abs(cov-baseCov) > 0.08 {
			t.Fatalf("level %d (%dx%d) alpha coverage %.3f drifted too far from base %.3f",
				i, rep.Levels[i].Width, rep.Levels[i].Height, cov, baseCov)
		}
	}
}

func TestTexMipFiltersBoundsAndFileIO(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 32),
				B: 128,
				A: 255,
			})
		}
	}

	for _, filter := range []string{"box", "bilinear", "lanczos"} {
		t.Run(filter, func(t *testing.T) {
			opts := DefaultTexMipOptions()
			opts.Filter = filter
			opts.MaxLevels = 3
			mips, rep, err := TexMip(src, opts)
			if err != nil {
				t.Fatalf("TexMip filter=%s failed: %v", filter, err)
			}
			if len(mips) != 3 || rep.LevelCount != 3 || rep.Filter != filter {
				t.Fatalf("unexpected filter=%s result: len=%d rep=%+v", filter, len(mips), rep)
			}
		})
	}

	// Test MinSize stops early
	optsMin := DefaultTexMipOptions()
	optsMin.MinSize = 4
	mipsMin, _, err := TexMip(src, optsMin)
	if err != nil {
		t.Fatalf("TexMip MinSize=4 failed: %v", err)
	}
	// 16x8 -> 8x4 -> 4x2 (both <= 4, stop!) => 3 levels
	if len(mipsMin) != 3 {
		t.Fatalf("MinSize=4 on 16x8 produced %d levels, want 3", len(mipsMin))
	}

	// Test TexMipFile with StripPath
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	if err := WritePNG(inPath, src); err != nil {
		t.Fatalf("write input PNG: %v", err)
	}
	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip", "preview.png")

	fOpts := DefaultTexMipOptions()
	fOpts.Filter = "lanczos"
	fOpts.Prefix = "lvl_"
	fOpts.StripPath = stripPath
	rep, err := TexMipFile(inPath, outDir, fOpts)
	if err != nil {
		t.Fatalf("TexMipFile failed: %v", err)
	}
	if rep.LevelCount != 5 || rep.Strip != stripPath || rep.OutDir != outDir {
		t.Fatalf("unexpected TexMipFile report: %+v", rep)
	}
	for _, lvl := range rep.Levels {
		p := filepath.Join(outDir, lvl.Filename)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing mip file %s: %v", p, err)
		}
	}

	// Verify strip dimensions: width = 16+8+4+2+1 = 31, height = 8.
	sf, err := os.Open(stripPath)
	if err != nil {
		t.Fatalf("open strip PNG: %v", err)
	}
	defer sf.Close()
	stripImg, _, err := image.Decode(sf)
	if err != nil {
		t.Fatalf("decode strip PNG: %v", err)
	}
	if stripImg.Bounds().Dx() != 31 || stripImg.Bounds().Dy() != 8 {
		t.Fatalf("strip bounds %dx%d, want 31x8", stripImg.Bounds().Dx(), stripImg.Bounds().Dy())
	}
}

func TestTexMipInvalidOptions(t *testing.T) {
	src := tmipMakeCheckerboard(8, 8)

	if _, _, err := TexMip(nil, DefaultTexMipOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	cases := []struct {
		name string
		mod  func(*TexMipOptions)
	}{
		{"bad filter", func(o *TexMipOptions) { o.Filter = "kaiser" }},
		{"alpha cutout negative", func(o *TexMipOptions) { o.AlphaCutout = -0.1 }},
		{"alpha cutout > 1", func(o *TexMipOptions) { o.AlphaCutout = 1.5 }},
		{"alpha cutout NaN", func(o *TexMipOptions) { o.AlphaCutout = math.NaN() }},
		{"min size negative", func(o *TexMipOptions) { o.MinSize = -1 }},
		{"max levels negative", func(o *TexMipOptions) { o.MaxLevels = -2 }},
		{"prefix slash", func(o *TexMipOptions) { o.Prefix = "sub/mip_" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultTexMipOptions()
			tc.mod(&o)
			if _, _, err := TexMip(src, o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
