package mediatrimsheet

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTrimsheetTexAllThemes(t *testing.T) {
	const sz = 128
	for _, themeStr := range TrimTexThemes() {
		theme := TrimTexTheme(themeStr)
		t.Run(themeStr, func(t *testing.T) {
			res, err := GenerateTrimTex(TrimTexOptions{
				Theme: theme,
				Size:  sz,
				Wear:  0.3,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("GenerateTrimTex(%s): %v", theme, err)
			}
			if res.Size != sz {
				t.Fatalf("got size %d, want %d", res.Size, sz)
			}

			outDir := t.TempDir()
			manifest, err := WriteTrimTexDir(outDir, res)
			if err != nil {
				t.Fatalf("WriteTrimTexDir(%s): %v", theme, err)
			}

			requiredMaps := []string{
				"albedo.png",
				"normal.png",
				"roughness.png",
				"metallic.png",
				"ao.png",
				"height.png",
				"orm.png",
			}
			if theme == TrimTexThemeSciFiPanel || theme == TrimTexThemeCyberTrim {
				if res.Emissive == nil || manifest.Emissive != "emissive.png" {
					t.Fatalf("expected emissive map for theme %s", theme)
				}
				requiredMaps = append(requiredMaps, "emissive.png")
			}

			decoded := make(map[string]*image.NRGBA, len(requiredMaps))
			for _, name := range requiredMaps {
				p := filepath.Join(outDir, name)
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", name, err)
				}
				img, err := png.Decode(f)
				f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", name, err)
				}
				if img.Bounds().Dx() != sz || img.Bounds().Dy() != sz {
					t.Fatalf("%s bounds = %dx%d, want %dx%d", name, img.Bounds().Dx(), img.Bounds().Dy(), sz, sz)
				}
				decoded[name] = mediatexpack.InternalToNRGBA(img)
			}

			// Verify ORM packing matches AO (R), Roughness (G), Metallic (B).
			orm := decoded["orm.png"]
			ao := decoded["ao.png"]
			rgh := decoded["roughness.png"]
			met := decoded["metallic.png"]
			for y := 0; y < sz; y += 7 {
				for x := 0; x < sz; x += 7 {
					op := orm.NRGBAAt(x, y)
					if op.R != ao.NRGBAAt(x, y).R || op.G != rgh.NRGBAAt(x, y).R || op.B != met.NRGBAAt(x, y).R {
						t.Fatalf("ORM mismatch at (%d,%d): orm=%+v ao=%d rgh=%d met=%d",
							x, y, op, ao.NRGBAAt(x, y).R, rgh.NRGBAAt(x, y).R, met.NRGBAAt(x, y).R)
					}
				}
			}

			// Verify trimsheet.json decodes and bands cover [0, 1] contiguously.
			rawJSON, err := os.ReadFile(filepath.Join(outDir, "trimsheet.json"))
			if err != nil {
				t.Fatalf("read trimsheet.json: %v", err)
			}
			var gotManifest TrimTexManifest
			if err := json.Unmarshal(rawJSON, &gotManifest); err != nil {
				t.Fatalf("unmarshal trimsheet.json: %v", err)
			}
			if gotManifest.Theme != theme || gotManifest.Size != sz {
				t.Fatalf("manifest header mismatch: %+v", gotManifest)
			}
			if len(gotManifest.Bands) < 5 {
				t.Fatalf("expected at least 5 bands for %s, got %d", theme, len(gotManifest.Bands))
			}

			totalPx := 0
			for i, b := range gotManifest.Bands {
				if b.Name == "" || b.Material == "" || b.HeightPx <= 0 {
					t.Fatalf("invalid band[%d]: %+v", i, b)
				}
				if i == 0 && b.VMin != 0 {
					t.Fatalf("first band vMin = %v, want 0", b.VMin)
				}
				if i > 0 && math.Abs(b.VMin-gotManifest.Bands[i-1].VMax) > 1e-12 {
					t.Fatalf("non-contiguous bands %d..%d: prev vMax=%v cur vMin=%v", i-1, i, gotManifest.Bands[i-1].VMax, b.VMin)
				}
				if b.VMax <= b.VMin {
					t.Fatalf("band[%d] inverted v range: [%v, %v]", i, b.VMin, b.VMax)
				}
				totalPx += b.HeightPx
			}
			if last := gotManifest.Bands[len(gotManifest.Bands)-1]; math.Abs(last.VMax-1.0) > 1e-12 {
				t.Fatalf("last band vMax = %v, want 1.0", last.VMax)
			}
			if totalPx != sz {
				t.Fatalf("sum of band heightPx = %d, want %d", totalPx, sz)
			}
		})
	}
}

func TestTrimsheetTexHorizontalSeamlessness(t *testing.T) {
	const sz = 128
	for _, themeStr := range TrimTexThemes() {
		theme := TrimTexTheme(themeStr)
		t.Run(themeStr, func(t *testing.T) {
			res, err := GenerateTrimTex(TrimTexOptions{
				Theme: theme,
				Size:  sz,
				Wear:  0.3,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("GenerateTrimTex: %v", err)
			}

			var seamHeightDiff, adjHeightDiff float64
			var seamAlbedoDiff, adjAlbedoDiff float64
			for y := range sz {
				h0 := float64(res.Height.NRGBAAt(0, y).R)
				h1 := float64(res.Height.NRGBAAt(1, y).R)
				hLast := float64(res.Height.NRGBAAt(sz-1, y).R)
				seamHeightDiff += math.Abs(h0 - hLast)
				adjHeightDiff += math.Abs(h0 - h1)

				a0 := res.Albedo.NRGBAAt(0, y)
				a1 := res.Albedo.NRGBAAt(1, y)
				aLast := res.Albedo.NRGBAAt(sz-1, y)
				seamAlbedoDiff += (math.Abs(float64(a0.R)-float64(aLast.R)) +
					math.Abs(float64(a0.G)-float64(aLast.G)) +
					math.Abs(float64(a0.B)-float64(aLast.B))) / 3.0
				adjAlbedoDiff += (math.Abs(float64(a0.R)-float64(a1.R)) +
					math.Abs(float64(a0.G)-float64(a1.G)) +
					math.Abs(float64(a0.B)-float64(a1.B))) / 3.0
			}
			seamHeightDiff /= float64(sz)
			adjHeightDiff /= float64(sz)
			seamAlbedoDiff /= float64(sz)
			adjAlbedoDiff /= float64(sz)

			// Seam delta between x=0 and x=sz-1 must stay close to adjacent interior pixel delta.
			if seamHeightDiff > math.Max(12.0, adjHeightDiff*2.5+2.0) {
				t.Fatalf("height seam discontinuity: seam=%.2f adj=%.2f", seamHeightDiff, adjHeightDiff)
			}
			if seamAlbedoDiff > math.Max(12.0, adjAlbedoDiff*2.5+2.0) {
				t.Fatalf("albedo seam discontinuity: seam=%.2f adj=%.2f", seamAlbedoDiff, adjAlbedoDiff)
			}
		})
	}
}

func TestTrimsheetTexDirectXNormalFlip(t *testing.T) {
	const sz = 128
	gl, err := GenerateTrimTex(TrimTexOptions{
		Theme:   TrimTexThemeSciFiPanel,
		Size:    sz,
		Wear:    0.3,
		DirectX: false,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("GenerateTrimTex OpenGL: %v", err)
	}
	dx, err := GenerateTrimTex(TrimTexOptions{
		Theme:   TrimTexThemeSciFiPanel,
		Size:    sz,
		Wear:    0.3,
		DirectX: true,
		Seed:    1,
	})
	if err != nil {
		t.Fatalf("GenerateTrimTex DirectX: %v", err)
	}

	flippedCount := 0
	for y := range sz {
		for x := range sz {
			pGL := gl.Normal.NRGBAAt(x, y)
			pDX := dx.Normal.NRGBAAt(x, y)
			if pGL.R != pDX.R || pGL.B != pDX.B {
				t.Fatalf("normal R/B changed at (%d,%d): gl=%+v dx=%+v", x, y, pGL, pDX)
			}
			sumG := int(pGL.G) + int(pDX.G)
			if sumG < 254 || sumG > 256 {
				t.Fatalf("normal G not inverted at (%d,%d): gl.G=%d dx.G=%d (sum=%d)", x, y, pGL.G, pDX.G, sumG)
			}
			if math.Abs(float64(pGL.G)-float64(pDX.G)) > 20 {
				flippedCount++
			}
		}
	}
	if flippedCount == 0 {
		t.Fatal("expected non-flat vertical normal slopes where DirectX flips green channel")
	}
}

func TestTrimsheetTexDeterminism(t *testing.T) {
	opts := TrimTexOptions{
		Theme: TrimTexThemeIndustrialMetal,
		Size:  128,
		Wear:  0.4,
		Seed:  1337,
	}
	dirA := t.TempDir()
	dirB := t.TempDir()

	resA, err := GenerateTrimTex(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	if _, err := WriteTrimTexDir(dirA, resA); err != nil {
		t.Fatalf("write A: %v", err)
	}

	resB, err := GenerateTrimTex(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if _, err := WriteTrimTexDir(dirB, resB); err != nil {
		t.Fatalf("write B: %v", err)
	}

	files := []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "ao.png", "height.png", "orm.png", "trimsheet.json"}
	for _, name := range files {
		a, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s differed across identical seeded runs", name)
		}
	}

	// Verify a different seed changes the output.
	opts.Seed = 9999
	resC, err := GenerateTrimTex(opts)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(resA.Albedo.Pix, resC.Albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo pixels")
	}
}

func TestTrimsheetTexValidationAndClamp(t *testing.T) {
	if _, err := GenerateTrimTex(TrimTexOptions{Theme: "not-a-theme", Size: 64}); err == nil {
		t.Fatal("expected error for invalid theme")
	}
	res, err := GenerateTrimTex(TrimTexOptions{Theme: TrimTexThemeOrnateWood, Size: 16})
	if err != nil {
		t.Fatalf("clamped small size failed: %v", err)
	}
	if res.Size != MinTrimTexSize {
		t.Fatalf("got clamped size %d, want %d", res.Size, MinTrimTexSize)
	}
}
