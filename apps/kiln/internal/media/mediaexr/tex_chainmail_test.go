package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexChainmailPatternsAndModes(t *testing.T) {
	patterns := []TexChainmailPattern{
		TexChainmailEuropean,
		TexChainmailJapanese,
		TexChainmailScale,
		TexChainmailBrigandine,
		TexChainmailRingmesh,
	}
	modes := []TexChainmailMode{
		TexChainmailAlbedo,
		TexChainmailHeight,
		TexChainmailMetallic,
		TexChainmailRoughness,
		TexChainmailMask,
	}

	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			maps, report, err := GenerateTexChainmailSet(TexChainmailOptions{
				Width:   96,
				Height:  96,
				Pattern: pat,
				Mode:    TexChainmailAlbedo,
				Rows:    6,
				Cols:    6,
				Wire:    0.24,
				Rust:    0.15,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("GenerateTexChainmailSet(%s) failed: %v", pat, err)
			}
			if report.Width != 96 || report.Height != 96 {
				t.Fatalf("unexpected dims: %dx%d", report.Width, report.Height)
			}
			if report.Pattern != string(pat) {
				t.Fatalf("expected pattern %q, got %q", pat, report.Pattern)
			}
			if report.Coverage <= 0.10 || report.Coverage >= 0.995 {
				t.Fatalf("%s: expected non-trivial metal coverage in (0.10, 0.995), got %.4f", pat, report.Coverage)
			}
			if report.ContrastStdDev <= 0.01 {
				t.Fatalf("%s: expected visible contrast, got %.6f", pat, report.ContrastStdDev)
			}

			// Verify every mode produces valid non-flat output and matches GenerateTexChainmail.
			for _, m := range modes {
				img, rep, err := GenerateTexChainmail(TexChainmailOptions{
					Width:   96,
					Height:  96,
					Pattern: pat,
					Mode:    m,
					Rows:    6,
					Cols:    6,
					Wire:    0.24,
					Rust:    0.15,
					Seed:    42,
				})
				if err != nil {
					t.Fatalf("GenerateTexChainmail(%s, %s) failed: %v", pat, m, err)
				}
				if rep.Mode != string(m) {
					t.Fatalf("expected mode %q, got %q", m, rep.Mode)
				}
				setImg := maps.MapForMode(m)
				if !bytes.Equal(img.Pix, setImg.Pix) {
					t.Fatalf("%s/%s: single-mode output differs from GenerateTexChainmailSet", pat, m)
				}
				if m != TexChainmailAlbedo {
					// Grayscale maps must have R == G == B and A == 255.
					minV, maxV := uint8(255), uint8(0)
					for i := 0; i < len(img.Pix); i += 4 {
						r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
						if r != g || g != b || a != 255 {
							t.Fatalf("%s/%s: non-grayscale or translucent pixel (%d,%d,%d,%d)", pat, m, r, g, b, a)
						}
						if r < minV {
							minV = r
						}
						if r > maxV {
							maxV = r
						}
					}
					if maxV-minV < 30 {
						t.Fatalf("%s/%s: grayscale dynamic range too narrow [%d..%d]", pat, m, minV, maxV)
					}
				}
			}
		})
	}
}

func TestTexChainmailSeamlessWrap(t *testing.T) {
	// Use odd rows/cols as well to verify seamless wrapping even with odd repeat counts.
	for _, pat := range []TexChainmailPattern{
		TexChainmailEuropean,
		TexChainmailJapanese,
		TexChainmailScale,
		TexChainmailBrigandine,
		TexChainmailRingmesh,
	} {
		t.Run(string(pat), func(t *testing.T) {
			const size = 128
			opts := TexChainmailOptions{
				Width:   size,
				Height:  size,
				Pattern: pat,
				Mode:    TexChainmailHeight,
				Rows:    5,
				Cols:    5,
				Wire:    0.24,
				Rust:    0.2,
				Seed:    7,
			}
			maps, _, err := GenerateTexChainmailSet(opts)
			if err != nil {
				t.Fatalf("GenerateTexChainmailSet(%s): %v", pat, err)
			}

			// Compare wrap-around edge gradient against average interior gradient.
			img := maps.Height
			var seamXSum, seamYSum, interiorXSum, interiorYSum float64
			for y := 0; y < size; y++ {
				left := float64(img.Pix[img.PixOffset(0, y)])
				right := float64(img.Pix[img.PixOffset(size-1, y)])
				seamXSum += math.Abs(left - right)

				midA := float64(img.Pix[img.PixOffset(size/2-1, y)])
				midB := float64(img.Pix[img.PixOffset(size/2, y)])
				interiorXSum += math.Abs(midA - midB)
			}
			for x := 0; x < size; x++ {
				top := float64(img.Pix[img.PixOffset(x, 0)])
				bot := float64(img.Pix[img.PixOffset(x, size-1)])
				seamYSum += math.Abs(top - bot)

				midA := float64(img.Pix[img.PixOffset(x, size/2-1)])
				midB := float64(img.Pix[img.PixOffset(x, size/2)])
				interiorYSum += math.Abs(midA - midB)
			}

			meanSeamX := seamXSum / size
			meanSeamY := seamYSum / size
			meanIntX := interiorXSum / size
			meanIntY := interiorYSum / size

			// Seam step should be comparable to adjacent-pixel step (not a sharp jump).
			if meanSeamX > math.Max(18.0, meanIntX*2.5+8.0) {
				t.Errorf("%s: horizontal seam discontinuity too large (seam=%.2f, interior=%.2f)", pat, meanSeamX, meanIntX)
			}
			if meanSeamY > math.Max(18.0, meanIntY*2.5+8.0) {
				t.Errorf("%s: vertical seam discontinuity too large (seam=%.2f, interior=%.2f)", pat, meanSeamY, meanIntY)
			}
		})
	}
}

func TestTexChainmailTransparentCutout(t *testing.T) {
	opaque, _, err := GenerateTexChainmail(TexChainmailOptions{
		Width:       64,
		Height:      64,
		Pattern:     TexChainmailEuropean,
		Mode:        TexChainmailAlbedo,
		Rows:        4,
		Cols:        4,
		Transparent: false,
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("opaque generate: %v", err)
	}
	for i := 3; i < len(opaque.Pix); i += 4 {
		if opaque.Pix[i] != 255 {
			t.Fatalf("expected opaque alpha=255 everywhere, got %d", opaque.Pix[i])
		}
	}

	trans, _, err := GenerateTexChainmail(TexChainmailOptions{
		Width:       64,
		Height:      64,
		Pattern:     TexChainmailEuropean,
		Mode:        TexChainmailAlbedo,
		Rows:        4,
		Cols:        4,
		Transparent: true,
		Seed:        3,
	})
	if err != nil {
		t.Fatalf("transparent generate: %v", err)
	}
	var zeroAlpha, fullAlpha int
	for i := 3; i < len(trans.Pix); i += 4 {
		switch trans.Pix[i] {
		case 0:
			zeroAlpha++
		case 255:
			fullAlpha++
		}
	}
	if zeroAlpha == 0 || fullAlpha == 0 {
		t.Fatalf("expected both transparent holes (A=0) and solid links (A=255), got zero=%d full=%d", zeroAlpha, fullAlpha)
	}
}

func TestTexChainmailRustToggle(t *testing.T) {
	cleanMaps, _, err := GenerateTexChainmailSet(TexChainmailOptions{
		Width:   64,
		Height:  64,
		Pattern: TexChainmailEuropean,
		Rows:    4,
		Cols:    4,
		Rust:    0.0,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("clean generate: %v", err)
	}
	rustyMaps, _, err := GenerateTexChainmailSet(TexChainmailOptions{
		Width:   64,
		Height:  64,
		Pattern: TexChainmailEuropean,
		Rows:    4,
		Cols:    4,
		Rust:    0.85,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("rusty generate: %v", err)
	}

	if bytes.Equal(cleanMaps.Albedo.Pix, rustyMaps.Albedo.Pix) {
		t.Fatal("expected rust=0.85 to change albedo compared to rust=0")
	}

	var cleanMetalSum, rustyMetalSum float64
	var cleanRoughSum, rustyRoughSum float64
	for i := 0; i < len(cleanMaps.Metallic.Pix); i += 4 {
		cleanMetalSum += float64(cleanMaps.Metallic.Pix[i])
		rustyMetalSum += float64(rustyMaps.Metallic.Pix[i])
		cleanRoughSum += float64(cleanMaps.Roughness.Pix[i])
		rustyRoughSum += float64(rustyMaps.Roughness.Pix[i])
	}
	if rustyMetalSum >= cleanMetalSum {
		t.Fatalf("expected rust to reduce metallic channel (clean=%.1f, rusty=%.1f)", cleanMetalSum, rustyMetalSum)
	}
	if rustyRoughSum <= cleanRoughSum {
		t.Fatalf("expected rust to increase roughness channel (clean=%.1f, rusty=%.1f)", cleanRoughSum, rustyRoughSum)
	}
}

func TestTexChainmailDeterminism(t *testing.T) {
	opts := TexChainmailOptions{
		Width:   64,
		Height:  64,
		Pattern: TexChainmailJapanese,
		Mode:    TexChainmailAlbedo,
		Rows:    4,
		Cols:    4,
		Wire:    0.26,
		Rust:    0.25,
		Seed:    99,
	}
	a, repA, err := GenerateTexChainmail(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	b, repB, err := GenerateTexChainmail(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("expected byte-identical deterministic output for identical seed")
	}
	if repA != repB {
		t.Fatalf("expected identical reports, got %+v vs %+v", repA, repB)
	}

	opts.Seed = 100
	c, _, err := GenerateTexChainmail(opts)
	if err != nil {
		t.Fatalf("different seed generate: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatal("expected different seed to produce different output")
	}
}

func TestTexChainmailMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	paths := TexChainmailOutputPaths{
		Primary:   filepath.Join(dir, "albedo.png"),
		Height:    filepath.Join(dir, "height.png"),
		Metallic:  filepath.Join(dir, "metallic.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Mask:      filepath.Join(dir, "mask.png"),
	}
	report, err := GenerateTexChainmailFiles(paths, TexChainmailOptions{
		Width:   48,
		Height:  48,
		Pattern: TexChainmailBrigandine,
		Mode:    TexChainmailAlbedo,
		Rows:    4,
		Cols:    4,
		Rust:    0.2,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("GenerateTexChainmailFiles: %v", err)
	}
	if report.Output != paths.Primary || report.OutHeight != paths.Height ||
		report.OutMetallic != paths.Metallic || report.OutRoughness != paths.Roughness ||
		report.OutMask != paths.Mask {
		t.Fatalf("unexpected report paths: %+v", report)
	}

	for name, p := range map[string]string{
		"primary":   paths.Primary,
		"height":    paths.Height,
		"metallic":  paths.Metallic,
		"roughness": paths.Roughness,
		"mask":      paths.Mask,
	} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s (%s): %v", name, p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s PNG: %v", name, err)
		}
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s: expected 48x48, got %dx%d", name, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}

func TestTexChainmailValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts TexChainmailOptions
	}{
		{"width-small", TexChainmailOptions{Width: 4, Height: 64}},
		{"height-large", TexChainmailOptions{Width: 64, Height: 9999}},
		{"bad-pattern", TexChainmailOptions{Width: 64, Height: 64, Pattern: "platemail"}},
		{"bad-mode", TexChainmailOptions{Width: 64, Height: 64, Mode: "normal"}},
		{"rows-large", TexChainmailOptions{Width: 64, Height: 64, Rows: 99}},
		{"cols-negative", TexChainmailOptions{Width: 64, Height: 64, Cols: -2}},
		{"wire-low", TexChainmailOptions{Width: 64, Height: 64, Wire: 0.05}},
		{"wire-high", TexChainmailOptions{Width: 64, Height: 64, Wire: 0.9}},
		{"rust-negative", TexChainmailOptions{Width: 64, Height: 64, Rust: -0.1}},
		{"rust-high", TexChainmailOptions{Width: 64, Height: 64, Rust: 1.5}},
		{"bad-metal-color", TexChainmailOptions{Width: 64, Height: 64, MetalColor: "nothex"}},
		{"bad-bg-color", TexChainmailOptions{Width: 64, Height: 64, BgColor: "#12345"}},
		{"bad-rust-color", TexChainmailOptions{Width: 64, Height: 64, RustColor: "#ZZZZZZ"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexChainmail(tc.opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
	if _, err := GenerateTexChainmailFile("", TexChainmailOptions{Width: 32, Height: 32}); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
