package texba

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBarbedWireAllStylesAndPNGOutputs(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tbrbwStyles))

	for _, style := range tbrbwStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "wire_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "barbedwire",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.35",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tbrbwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal json: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("style %s: unexpected envelope: %+v", style, doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("style %s: unexpected metadata: %+v", style, doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance %.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: implausible meanRoughness %.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO %.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff %.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanRoughByStyle[style] = doc.MeanRoughness

			wantFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range wantFiles {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("style %s: %s path=%q want %q", style, name, gotPath, wantPath)
				}
				f, err := os.Open(gotPath)
				if err != nil {
					t.Fatalf("style %s: open %s: %v", style, gotPath, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("style %s: decode %s: %v", style, gotPath, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v want 64x64", style, name, img.Bounds())
				}
			}

			// Verify tangent-space normal Z points outward (B >= 128).
			normalImg := clikittest.ReadNRGBA(t, doc.Normal)
			for i := 0; i < len(normalImg.Pix); i += 4 {
				if normalImg.Pix[i+2] < 128 {
					t.Fatalf("style %s: normal Z below 128 at byte %d: B=%d", style, i, normalImg.Pix[i+2])
				}
			}

			// Verify grayscale maps have R==G==B.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				gImg := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(gImg.Pix); i += 4 {
					if gImg.Pix[i] != gImg.Pix[i+1] || gImg.Pix[i+1] != gImg.Pix[i+2] {
						t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)",
							style, p, gImg.Pix[i], gImg.Pix[i+1], gImg.Pix[i+2])
					}
				}
			}
		})
	}

	// Physical PBR sanity: rusted barbed wire must be rougher than razor stainless concertina.
	if meanRoughByStyle["rusted"] <= meanRoughByStyle["razor"]+0.08 {
		t.Fatalf("expected rusted meanRoughness (%.4f) > razor (%.4f) + 0.08",
			meanRoughByStyle["rusted"], meanRoughByStyle["razor"])
	}

	// Text mode verification.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "barbedwire",
		"-o", textDir,
		"-style", "razor",
		"-size", "32",
		"-repeat", "1",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=razor") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexBarbedWireDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "1337"},
		{outB, "1337"},
		{outC, "1338"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "barbedwire",
			"-o", tc.out,
			"-style", "rusted",
			"-size", "48",
			"-repeat", "2",
			"-wear", "0.6",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed %s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read a/%s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read b/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical for identical seed", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("expected different seed to produce different albedo.png")
	}
}

func TestTexBarbedWireWearAndTintVariations(t *testing.T) {
	lowWear, err := tbrbwSynthesize(tbrbwOptions{
		Style:  "twisted",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tbrbwSynthesize(tbrbwOptions{
		Style:  "twisted",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   1.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.meanRoughness <= lowWear.meanRoughness+0.03 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.03",
			highWear.meanRoughness, lowWear.meanRoughness)
	}
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected -wear variation to alter albedo")
	}

	tintedRed, err := tbrbwSynthesize(tbrbwOptions{
		Style:  "razor",
		Width:  48,
		Height: 48,
		Repeat: 2,
		Tint:   "#CC3322",
		Wear:   0.2,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("tintedRed: %v", err)
	}
	var sumR, sumB float64
	for i := 0; i < len(tintedRed.albedo.Pix); i += 4 {
		sumR += float64(tintedRed.albedo.Pix[i])
		sumB += float64(tintedRed.albedo.Pix[i+2])
	}
	if sumR <= sumB*1.8 {
		t.Fatalf("expected red tint to strongly bias R over B: sumR=%.0f sumB=%.0f", sumR, sumB)
	}
}

func TestTexBarbedWireCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "barbedwire"},
		{"gen", "tex", "barbedwire", "-o", outDir, "extra-arg"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-size", "8"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "barbedwire", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
