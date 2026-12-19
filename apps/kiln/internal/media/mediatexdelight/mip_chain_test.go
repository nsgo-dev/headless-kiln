package mediatexdelight

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestMipChainFull64x64(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 4), B: 128, A: 255})
		}
	}

	mips, rep, err := GenerateMipChain(src, MipChainOptions{})
	if err != nil {
		t.Fatalf("GenerateMipChain: %v", err)
	}

	wantDims := [][2]int{
		{64, 64},
		{32, 32},
		{16, 16},
		{8, 8},
		{4, 4},
		{2, 2},
		{1, 1},
	}
	if len(mips) != len(wantDims) {
		t.Fatalf("got %d mips, want %d", len(mips), len(wantDims))
	}
	if len(rep.Levels) != len(wantDims) {
		t.Fatalf("got %d report levels, want %d", len(rep.Levels), len(wantDims))
	}
	if rep.Filter != "box" || rep.ColorSpace != "srgb" {
		t.Fatalf("unexpected defaults: filter=%q colorspace=%q", rep.Filter, rep.ColorSpace)
	}
	for i, want := range wantDims {
		b := mips[i].Bounds()
		if b.Dx() != want[0] || b.Dy() != want[1] {
			t.Errorf("mip %d image dims = %dx%d, want %dx%d", i, b.Dx(), b.Dy(), want[0], want[1])
		}
		lvl := rep.Levels[i]
		if lvl.Level != i || lvl.Width != want[0] || lvl.Height != want[1] {
			t.Errorf("mip %d report = %+v, want %dx%d", i, lvl, want[0], want[1])
		}
	}
}

func TestMipChainMinSizeAndMaxLevels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}

	mips, _, err := GenerateMipChain(src, MipChainOptions{MinSize: 8})
	if err != nil {
		t.Fatalf("MinSize=8: %v", err)
	}
	wantMin := [][2]int{{64, 32}, {32, 16}, {16, 8}, {8, 8}}
	if len(mips) != len(wantMin) {
		t.Fatalf("MinSize=8: got %d mips, want %d", len(mips), len(wantMin))
	}
	for i, w := range wantMin {
		b := mips[i].Bounds()
		if b.Dx() != w[0] || b.Dy() != w[1] {
			t.Errorf("MinSize=8 mip %d = %dx%d, want %dx%d", i, b.Dx(), b.Dy(), w[0], w[1])
		}
	}

	mipsCap, _, err := GenerateMipChain(src, MipChainOptions{MaxLevels: 3})
	if err != nil {
		t.Fatalf("MaxLevels=3: %v", err)
	}
	if len(mipsCap) != 3 {
		t.Fatalf("MaxLevels=3: got %d mips, want 3", len(mipsCap))
	}
}

func TestMipChainSRGBvsLinearCheckerboard(t *testing.T) {
	// 1px black and white checkerboard: 50% 0 and 50% 255.
	// In linear light, mean is 0.5 -> sRGB ~188; in naive sRGB/linear-mode average, mean is 128.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(0)
			if (x+y)%2 == 0 {
				v = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	srgbMips, _, err := GenerateMipChain(src, MipChainOptions{Filter: "box", ColorSpace: "srgb"})
	if err != nil {
		t.Fatalf("srgb: %v", err)
	}
	linMips, _, err := GenerateMipChain(src, MipChainOptions{Filter: "box", ColorSpace: "linear"})
	if err != nil {
		t.Fatalf("linear: %v", err)
	}

	srgbVal := srgbMips[1].NRGBAAt(0, 0).R
	linVal := linMips[1].NRGBAAt(0, 0).R
	if srgbVal < 185 || srgbVal > 190 {
		t.Errorf("srgb checkerboard mip1 R = %d, want ~187-188", srgbVal)
	}
	if linVal < 127 || linVal > 128 {
		t.Errorf("linear checkerboard mip1 R = %d, want ~127-128", linVal)
	}
	if srgbVal <= linVal+50 {
		t.Errorf("expected srgb mip (%d) to be significantly brighter than linear mip (%d)", srgbVal, linVal)
	}
}

func TestMipChainNormalRenormalization(t *testing.T) {
	// Alternating steeply tilted tangent-space normals: (+0.8, 0, +0.6) and (-0.8, 0, +0.6).
	// Unnormalized average is (0, 0, 0.6) (length 0.6 -> B ~ 204);
	// renormalized unit vector is (0, 0, 1.0) (length 1.0 -> B = 255).
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	left := color.NRGBA{
		R: uint8(math.Round((0.8*0.5 + 0.5) * 255)),
		G: uint8(math.Round((0.0*0.5 + 0.5) * 255)),
		B: uint8(math.Round((0.6*0.5 + 0.5) * 255)),
		A: 255,
	}
	right := color.NRGBA{
		R: uint8(math.Round((-0.8*0.5 + 0.5) * 255)),
		G: uint8(math.Round((0.0*0.5 + 0.5) * 255)),
		B: uint8(math.Round((0.6*0.5 + 0.5) * 255)),
		A: 255,
	}
	for y := range 32 {
		for x := range 32 {
			if x%2 == 0 {
				src.SetNRGBA(x, y, left)
			} else {
				src.SetNRGBA(x, y, right)
			}
		}
	}

	mips, _, err := GenerateMipChain(src, MipChainOptions{Filter: "box", ColorSpace: "normal"})
	if err != nil {
		t.Fatalf("normal: %v", err)
	}

	for level := 1; level < len(mips); level++ {
		m := mips[level]
		b := m.Bounds()
		for y := range b.Dy() {
			for x := range b.Dx() {
				c := m.NRGBAAt(x, y)
				nx := float64(c.R)/255.0*2.0 - 1.0
				ny := float64(c.G)/255.0*2.0 - 1.0
				nz := float64(c.B)/255.0*2.0 - 1.0
				mag := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if math.Abs(mag-1.0) > 0.03 {
					t.Fatalf("level %d (%d,%d) normal=(%.3f,%.3f,%.3f) mag=%.4f, want ~1.0",
						level, x, y, nx, ny, nz, mag)
				}
			}
		}
	}
}

func TestMipChainAlphaCoveragePreservation(t *testing.T) {
	// Foliage/branch alpha mask: 64x64 transparent canvas with leaf clusters and thin
	// twigs whose edges and thin features blur below 0.5 under naive downsampling.
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	type leaf struct {
		cx, cy, rx, ry float64
	}
	leaves := []leaf{
		{18, 16, 10, 5},
		{44, 18, 9, 4.5},
		{28, 34, 12, 5.5},
		{48, 44, 8, 4},
		{16, 48, 7, 3.5},
		{36, 52, 6, 3},
	}
	for y := range 64 {
		for x := range 64 {
			opaque := false
			// Thin 1px stem and diagonal twigs.
			if x == 32 && y >= 8 && y <= 58 {
				opaque = true
			}
			if math.Abs(float64(y)-(0.5*float64(x)+10)) < 0.75 && x >= 10 && x <= 54 {
				opaque = true
			}
			for _, lf := range leaves {
				dx := (float64(x) + 0.5 - lf.cx) / lf.rx
				dy := (float64(y) + 0.5 - lf.cy) / lf.ry
				if dx*dx+dy*dy <= 1.0 {
					opaque = true
					break
				}
			}
			a := uint8(0)
			if opaque {
				a = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 160, B: 50, A: a})
		}
	}

	mipsUnscaled, _, err := GenerateMipChain(src, MipChainOptions{Filter: "box", ColorSpace: "srgb"})
	if err != nil {
		t.Fatalf("no cutoff: %v", err)
	}
	mipsCov, repCov, err := GenerateMipChain(src, MipChainOptions{
		Filter:      "box",
		ColorSpace:  "srgb",
		AlphaCutoff: 0.5,
	})
	if err != nil {
		t.Fatalf("with cutoff: %v", err)
	}

	target := repCov.Levels[0].Coverage
	if target <= 0.1 || target >= 0.9 {
		t.Fatalf("unexpected mip0 coverage: %.4f", target)
	}

	for _, lvlIdx := range []int{1, 2, 3} {
		lvl := repCov.Levels[lvlIdx]
		unscaledCov := mipcMeasureImageCoverage(mipsUnscaled[lvlIdx], 0.5)
		preservedErr := math.Abs(lvl.Coverage - target)
		unscaledErr := math.Abs(unscaledCov - target)
		if preservedErr > 0.05 {
			t.Errorf("level %d (%dx%d): preserved coverage=%.4f, target=%.4f (unscaled=%.4f, alphaScale=%.4f)",
				lvlIdx, lvl.Width, lvl.Height, lvl.Coverage, target, unscaledCov, lvl.AlphaScale)
		}
		if preservedErr > unscaledErr+1e-6 {
			t.Errorf("level %d: preserved error %.4f worse than unscaled error %.4f",
				lvlIdx, preservedErr, unscaledErr)
		}
		actual := mipcMeasureImageCoverage(mipsCov[lvlIdx], 0.5)
		if math.Abs(actual-lvl.Coverage) > 1e-5 {
			t.Errorf("level %d: reported coverage %.6f != actual %.6f", lvlIdx, lvl.Coverage, actual)
		}
	}
}

func TestMipChainFiltersAndDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*7 + y*13) % 256),
				G: uint8((x*11 + y*5) % 256),
				B: uint8((x*3 + y*17) % 256),
				A: 255,
			})
		}
	}

	for _, filter := range []string{"box", "bilinear", "lanczos"} {
		opts := MipChainOptions{Filter: filter, ColorSpace: "srgb"}
		mipsA, _, err := GenerateMipChain(src, opts)
		if err != nil {
			t.Fatalf("filter %s run 1: %v", filter, err)
		}
		mipsB, _, err := GenerateMipChain(src, opts)
		if err != nil {
			t.Fatalf("filter %s run 2: %v", filter, err)
		}
		if len(mipsA) != len(mipsB) {
			t.Fatalf("filter %s: mip count mismatch %d vs %d", filter, len(mipsA), len(mipsB))
		}
		for i := range mipsA {
			if !bytes.Equal(mipsA[i].Pix, mipsB[i].Pix) {
				t.Fatalf("filter %s mip %d not deterministic", filter, i)
			}
		}
	}
}

func TestMipChainFileRoundTripAndStrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip.png")

	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 4), B: 96, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG input: %v", err)
	}

	rep, err := GenerateMipChainFile(inPath, outDir, MipChainOptions{
		Filter:     "lanczos",
		ColorSpace: "srgb",
		StripPath:  stripPath,
	})
	if err != nil {
		t.Fatalf("GenerateMipChainFile: %v", err)
	}

	if len(rep.Levels) != 7 {
		t.Fatalf("got %d levels, want 7", len(rep.Levels))
	}
	if rep.TotalBytes <= 0 {
		t.Errorf("expected TotalBytes > 0, got %d", rep.TotalBytes)
	}
	if rep.StripPath != stripPath {
		t.Errorf("StripPath = %q, want %q", rep.StripPath, stripPath)
	}

	// Verify all mip PNGs exist with expected dimensions.
	for i, lvl := range rep.Levels {
		if lvl.File == "" {
			t.Fatalf("level %d missing File", i)
		}
		f, err := os.Open(filepath.Join(outDir, lvl.File))
		if err != nil {
			t.Fatalf("open %s: %v", lvl.File, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", lvl.File, err)
		}
		if img.Bounds().Dx() != lvl.Width || img.Bounds().Dy() != lvl.Height {
			t.Errorf("%s dims = %dx%d, want %dx%d", lvl.File, img.Bounds().Dx(), img.Bounds().Dy(), lvl.Width, lvl.Height)
		}
	}

	// Verify strip dimensions: 64 + 32 + 16 + 8 + 4 + 2 + 1 = 127 x 64.
	sf, err := os.Open(stripPath)
	if err != nil {
		t.Fatalf("open strip: %v", err)
	}
	stripImg, err := png.Decode(sf)
	sf.Close()
	if err != nil {
		t.Fatalf("decode strip: %v", err)
	}
	if stripImg.Bounds().Dx() != 127 || stripImg.Bounds().Dy() != 64 {
		t.Errorf("strip dims = %dx%d, want 127x64", stripImg.Bounds().Dx(), stripImg.Bounds().Dy())
	}

	// Verify mipchain.json round-trips cleanly.
	raw, err := os.ReadFile(filepath.Join(outDir, "mipchain.json"))
	if err != nil {
		t.Fatalf("read mipchain.json: %v", err)
	}
	var parsed MipChainReport
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal mipchain.json: %v", err)
	}
	if len(parsed.Levels) != 7 || parsed.Filter != "lanczos" || parsed.ColorSpace != "srgb" {
		t.Errorf("unexpected parsed manifest: %+v", parsed)
	}

	// Byte-for-byte determinism on file output.
	outDir2 := filepath.Join(dir, "mips2")
	stripPath2 := filepath.Join(dir, "strip2.png")
	if _, err := GenerateMipChainFile(inPath, outDir2, MipChainOptions{
		Filter:     "lanczos",
		ColorSpace: "srgb",
		StripPath:  stripPath2,
	}); err != nil {
		t.Fatalf("GenerateMipChainFile run 2: %v", err)
	}
	s1, _ := os.ReadFile(stripPath)
	s2, _ := os.ReadFile(stripPath2)
	if !bytes.Equal(s1, s2) {
		t.Errorf("strip PNG output is not byte-deterministic")
	}
	m1, _ := os.ReadFile(filepath.Join(outDir, "mip_01.png"))
	m2, _ := os.ReadFile(filepath.Join(outDir2, "mip_01.png"))
	if !bytes.Equal(m1, m2) {
		t.Errorf("mip_01.png output is not byte-deterministic")
	}
}

func TestMipChainValidationErrors(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if _, _, err := GenerateMipChain(nil, MipChainOptions{}); err == nil {
		t.Error("expected error for nil image")
	}
	if _, _, err := GenerateMipChain(src, MipChainOptions{Filter: "cubic"}); err == nil {
		t.Error("expected error for invalid filter")
	}
	if _, _, err := GenerateMipChain(src, MipChainOptions{ColorSpace: "hsv"}); err == nil {
		t.Error("expected error for invalid colorspace")
	}
	if _, _, err := GenerateMipChain(src, MipChainOptions{MinSize: -1}); err == nil {
		t.Error("expected error for negative min-size")
	}
	if _, _, err := GenerateMipChain(src, MipChainOptions{MaxLevels: -1}); err == nil {
		t.Error("expected error for negative max-levels")
	}
	if _, _, err := GenerateMipChain(src, MipChainOptions{AlphaCutoff: 1.5}); err == nil {
		t.Error("expected error for alpha-cutoff > 1")
	}
}
