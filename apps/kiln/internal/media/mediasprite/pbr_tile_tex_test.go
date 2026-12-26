package mediasprite

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPBRTileTexAllPresets(t *testing.T) {
	presets := AllPBRTilePresets()
	if len(presets) != 10 {
		t.Fatalf("expected 10 presets, got %d", len(presets))
	}

	expectedNames := []string{
		"albedo.png",
		"normal.png",
		"roughness.png",
		"metallic.png",
		"ao.png",
		"height.png",
		"orm.png",
	}

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), string(preset))
			set, err := GeneratePBRTileTex(PBRTileTexOptions{
				Preset:  preset,
				Size:    64,
				Scale:   4,
				Wear:    0.3,
				WearSet: true,
				Seed:    42,
				SeedSet: true,
			})
			if err != nil {
				t.Fatalf("GeneratePBRTileTex(%s): %v", preset, err)
			}
			files, err := WritePBRTileTex(func(name string) string { return filepath.Join(outDir, name+".png") }, set)
			if err != nil {
				t.Fatalf("WritePBRTileTex(%s): %v", preset, err)
			}
			if len(files) != 7 {
				t.Fatalf("expected 7 files, got %d", len(files))
			}

			for _, name := range expectedNames {
				p := filepath.Join(outDir, name)
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatalf("read %s: %v", name, err)
				}
				img, err := png.Decode(bytes.NewReader(raw))
				if err != nil {
					t.Fatalf("decode %s: %v", name, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s size = %dx%d, want 64x64", name, img.Bounds().Dx(), img.Bounds().Dy())
				}
			}
		})
	}
}

func TestPBRTileTexSeamless(t *testing.T) {
	presets := []PBRTilePreset{
		PBRTileBrick,
		PBRTileCobblestone,
		PBRTileWoodPlanks,
		PBRTileSandRipples,
	}

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			const sz = 128
			set, err := GeneratePBRTileTex(PBRTileTexOptions{
				Preset:  preset,
				Size:    sz,
				Scale:   4,
				Wear:    0.3,
				WearSet: true,
				Seed:    7,
				SeedSet: true,
			})
			if err != nil {
				t.Fatalf("GeneratePBRTileTex(%s): %v", preset, err)
			}

			// Check height and albedo wrap continuity: average pixel delta across
			// the wrap boundary (x=0 vs x=sz-1, y=0 vs y=sz-1) must stay close to
			// the interior adjacent-pixel step delta.
			for _, tc := range []struct {
				name string
				img  *image.NRGBA
			}{
				{"height", set.Height},
				{"albedo", set.Albedo},
				{"normal", set.Normal},
			} {
				seamX := meanColDiff(tc.img, 0, sz-1)
				seamY := meanRowDiff(tc.img, 0, sz-1)
				intX := meanInteriorColDiff(tc.img)
				intY := meanInteriorRowDiff(tc.img)

				// Allow small tolerance above interior step average (at most 2.5x interior + 6).
				maxX := intX*2.5 + 6.0
				maxY := intY*2.5 + 6.0
				if seamX > maxX {
					t.Errorf("%s %s horizontal seam delta %.2f exceeds limit %.2f (interior %.2f)", preset, tc.name, seamX, maxX, intX)
				}
				if seamY > maxY {
					t.Errorf("%s %s vertical seam delta %.2f exceeds limit %.2f (interior %.2f)", preset, tc.name, seamY, maxY, intY)
				}
			}
		})
	}
}

func TestPBRTileTexDirectXNormal(t *testing.T) {
	glSet, err := GeneratePBRTileTex(PBRTileTexOptions{
		Preset:  PBRTileCobblestone,
		Size:    64,
		Scale:   4,
		DirectX: false,
		Seed:    11,
		SeedSet: true,
	})
	if err != nil {
		t.Fatalf("OpenGL generate: %v", err)
	}
	dxSet, err := GeneratePBRTileTex(PBRTileTexOptions{
		Preset:  PBRTileCobblestone,
		Size:    64,
		Scale:   4,
		DirectX: true,
		Seed:    11,
		SeedSet: true,
	})
	if err != nil {
		t.Fatalf("DirectX generate: %v", err)
	}

	sloped := 0
	for y := range 64 {
		for x := range 64 {
			gl := glSet.Normal.NRGBAAt(x, y)
			dx := dxSet.Normal.NRGBAAt(x, y)
			if gl.R != dx.R || gl.B != dx.B || gl.A != 255 || dx.A != 255 {
				t.Fatalf("pixel (%d,%d) R/B/A mismatch: gl=%+v dx=%+v", x, y, gl, dx)
			}
			// Inverted G channel: gl.G + dx.G == 255 (or 256 at exact 0.5 midpoint).
			sum := int(gl.G) + int(dx.G)
			if sum < 254 || sum > 256 {
				t.Fatalf("pixel (%d,%d) G not inverted: gl.G=%d dx.G=%d (sum=%d)", x, y, gl.G, dx.G, sum)
			}
			if gl.G < 110 || gl.G > 145 {
				sloped++
			}
		}
	}
	if sloped < 100 {
		t.Fatalf("expected substantial sloped normal pixels, got %d", sloped)
	}
}

func TestPBRTileTexORMChannelMatch(t *testing.T) {
	set, err := GeneratePBRTileTex(PBRTileTexOptions{
		Preset:  PBRTileMetalPlate,
		Size:    64,
		Scale:   4,
		Wear:    0.5,
		WearSet: true,
		Seed:    9,
		SeedSet: true,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for y := range 64 {
		for x := range 64 {
			orm := set.ORM.NRGBAAt(x, y)
			ao := set.AO.NRGBAAt(x, y)
			rough := set.Roughness.NRGBAAt(x, y)
			metal := set.Metallic.NRGBAAt(x, y)
			if orm.R != ao.R || orm.G != rough.R || orm.B != metal.R || orm.A != 255 {
				t.Fatalf("pixel (%d,%d) ORM=%+v != (AO=%d, Rough=%d, Metal=%d, A=255)",
					x, y, orm, ao.R, rough.R, metal.R)
			}
		}
	}
}

func TestPBRTileTexDeterminism(t *testing.T) {
	opts := PBRTileTexOptions{
		Preset:  PBRTileHexScifi,
		Size:    64,
		Scale:   3,
		Wear:    0.4,
		WearSet: true,
		Tint:    "#e0f0ff",
		Seed:    12345,
		SeedSet: true,
	}

	dir1 := filepath.Join(t.TempDir(), "run1")
	dir2 := filepath.Join(t.TempDir(), "run2")

	set1, err := GeneratePBRTileTex(opts)
	if err != nil {
		t.Fatalf("run1 generate: %v", err)
	}
	files1, err := WritePBRTileTex(func(name string) string { return filepath.Join(dir1, name+".png") }, set1)
	if err != nil {
		t.Fatalf("run1 write: %v", err)
	}

	set2, err := GeneratePBRTileTex(opts)
	if err != nil {
		t.Fatalf("run2 generate: %v", err)
	}
	files2, err := WritePBRTileTex(func(name string) string { return filepath.Join(dir2, name+".png") }, set2)
	if err != nil {
		t.Fatalf("run2 write: %v", err)
	}

	for key, p1 := range files1 {
		b1, err := os.ReadFile(p1)
		if err != nil {
			t.Fatalf("read run1 %s: %v", key, err)
		}
		b2, err := os.ReadFile(files2[key])
		if err != nil {
			t.Fatalf("read run2 %s: %v", key, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s PNG bytes differ across identical runs", key)
		}
	}
}

func TestPBRTileTexValidationAndTint(t *testing.T) {
	if _, err := GeneratePBRTileTex(PBRTileTexOptions{Preset: "not-a-preset"}); err == nil {
		t.Fatal("expected error for invalid preset")
	}
	if _, err := GeneratePBRTileTex(PBRTileTexOptions{Preset: PBRTileBrick, Tint: "zzzzzz"}); err == nil {
		t.Fatal("expected error for invalid tint")
	}

	// Zero-red tint (#00ff00) must zero out red channel of albedo.
	set, err := GeneratePBRTileTex(PBRTileTexOptions{
		Preset: PBRTileBrick,
		Size:   64,
		Tint:   "#00ff00",
	})
	if err != nil {
		t.Fatalf("tinted generate: %v", err)
	}
	for y := range 64 {
		for x := range 64 {
			if p := set.Albedo.NRGBAAt(x, y); p.R != 0 || p.B != 0 {
				t.Fatalf("expected R=0,B=0 with #00ff00 tint at (%d,%d), got %+v", x, y, p)
			}
		}
	}
}

func meanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	sum := 0.0
	for y := range h {
		a := img.NRGBAAt(x0, y)
		b := img.NRGBAAt(x1, y)
		sum += (math.Abs(float64(a.R)-float64(b.R)) +
			math.Abs(float64(a.G)-float64(b.G)) +
			math.Abs(float64(a.B)-float64(b.B))) / 3.0
	}
	return sum / float64(h)
}

func meanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	sum := 0.0
	for x := range w {
		a := img.NRGBAAt(x, y0)
		b := img.NRGBAAt(x, y1)
		sum += (math.Abs(float64(a.R)-float64(b.R)) +
			math.Abs(float64(a.G)-float64(b.G)) +
			math.Abs(float64(a.B)-float64(b.B))) / 3.0
	}
	return sum / float64(w)
}

func meanInteriorColDiff(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	sum := 0.0
	count := 0
	for x := 0; x < w-1; x++ {
		for y := range h {
			a := img.NRGBAAt(x, y)
			b := img.NRGBAAt(x+1, y)
			sum += (math.Abs(float64(a.R)-float64(b.R)) +
				math.Abs(float64(a.G)-float64(b.G)) +
				math.Abs(float64(a.B)-float64(b.B))) / 3.0
			count++
		}
	}
	return sum / float64(count)
}

func meanInteriorRowDiff(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	sum := 0.0
	count := 0
	for y := 0; y < h-1; y++ {
		for x := range w {
			a := img.NRGBAAt(x, y)
			b := img.NRGBAAt(x, y+1)
			sum += (math.Abs(float64(a.R)-float64(b.R)) +
				math.Abs(float64(a.G)-float64(b.G)) +
				math.Abs(float64(a.B)-float64(b.B))) / 3.0
			count++
		}
	}
	return sum / float64(count)
}
