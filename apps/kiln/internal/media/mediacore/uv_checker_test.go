package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestUVCheckerAllStylesAndSizes(t *testing.T) {
	sizes := []int{256, 512}
	for _, typ := range UVCheckerTypes() {
		for _, sz := range sizes {
			res, err := GenerateUVChecker(UVCheckerOptions{
				Type:     UVCheckerType(typ),
				Size:     sz,
				Tiles:    8,
				Subtiles: 4,
				Labels:   true,
			})
			if err != nil {
				t.Fatalf("GenerateUVChecker(%s, %d): %v", typ, sz, err)
			}
			if res.Image.Bounds().Dx() != sz || res.Image.Bounds().Dy() != sz {
				t.Fatalf("%s size=%d: got bounds %v", typ, sz, res.Image.Bounds())
			}

			var buf bytes.Buffer
			if err := mediaexr.EncodePNG(&buf, res.Image); err != nil {
				t.Fatalf("EncodePNG(%s, %d): %v", typ, sz, err)
			}
			decoded, err := png.Decode(&buf)
			if err != nil {
				t.Fatalf("png.Decode(%s, %d): %v", typ, sz, err)
			}
			if _, ok := decoded.(*image.RGBA); !ok {
				t.Fatalf("%s size=%d: decoded type = %T, want *image.RGBA", typ, sz, decoded)
			}
			if decoded.Bounds().Dx() != sz || decoded.Bounds().Dy() != sz {
				t.Fatalf("%s size=%d: decoded bounds = %v", typ, sz, decoded.Bounds())
			}
		}
	}
}

func TestUVCheckerColorGridQuadrantsAndLabels(t *testing.T) {
	withLabels, err := GenerateUVChecker(UVCheckerOptions{
		Type:     UVCheckerColorGrid,
		Size:     512,
		Tiles:    8,
		Subtiles: 4,
		Labels:   true,
	})
	if err != nil {
		t.Fatalf("GenerateUVChecker(labels=true): %v", err)
	}
	noLabels, err := GenerateUVChecker(UVCheckerOptions{
		Type:     UVCheckerColorGrid,
		Size:     512,
		Tiles:    8,
		Subtiles: 4,
		Labels:   false,
	})
	if err != nil {
		t.Fatalf("GenerateUVChecker(labels=false): %v", err)
	}

	if bytes.Equal(withLabels.Image.Pix, noLabels.Image.Pix) {
		t.Fatalf("expected color-grid with labels=true to differ from labels=false")
	}

	// Sample off-center interior pixels in the 4 quadrants (avoiding grid lines and labels).
	pts := [4]image.Point{
		{X: 18, Y: 18},   // top-left quadrant
		{X: 460, Y: 18},  // top-right quadrant
		{X: 18, Y: 460},  // bottom-left quadrant
		{X: 460, Y: 460}, // bottom-right quadrant
	}
	seen := make(map[color.RGBA]bool)
	for _, p := range pts {
		c := noLabels.Image.RGBAAt(p.X, p.Y)
		seen[c] = true
	}
	if len(seen) < 4 {
		t.Fatalf("expected 4 distinct quadrant tile colors in color-grid, got %d unique colors", len(seen))
	}
}

func TestUVCheckerGradientRamp(t *testing.T) {
	const sz = 256
	res, err := GenerateUVChecker(UVCheckerOptions{
		Type:     UVCheckerGradient,
		Size:     sz,
		Tiles:    8,
		Subtiles: 4,
		Labels:   false,
	})
	if err != nil {
		t.Fatalf("GenerateUVChecker(gradient): %v", err)
	}

	tl := res.Image.RGBAAt(0, 0)
	br := res.Image.RGBAAt(sz-1, sz-1)

	if tl.R > 8 || tl.G > 8 {
		t.Fatalf("gradient (0,0) expected low R/G, got %+v", tl)
	}
	if br.R < 245 || br.G < 245 {
		t.Fatalf("gradient (%d,%d) expected high R/G, got %+v", sz-1, sz-1, br)
	}
	if tl.A != 255 || br.A != 255 {
		t.Fatalf("gradient corners expected opaque alpha 255, got tl=%d br=%d", tl.A, br.A)
	}
}

func TestUVCheckerDeterminism(t *testing.T) {
	for _, typ := range UVCheckerTypes() {
		opts := UVCheckerOptions{
			Type:     UVCheckerType(typ),
			Size:     256,
			Tiles:    8,
			Subtiles: 4,
			Labels:   true,
		}
		a, err := GenerateUVChecker(opts)
		if err != nil {
			t.Fatalf("first GenerateUVChecker(%s): %v", typ, err)
		}
		b, err := GenerateUVChecker(opts)
		if err != nil {
			t.Fatalf("second GenerateUVChecker(%s): %v", typ, err)
		}

		var bufA, bufB bytes.Buffer
		if err := mediaexr.EncodePNG(&bufA, a.Image); err != nil {
			t.Fatalf("EncodePNG A (%s): %v", typ, err)
		}
		if err := mediaexr.EncodePNG(&bufB, b.Image); err != nil {
			t.Fatalf("EncodePNG B (%s): %v", typ, err)
		}
		if !bytes.Equal(bufA.Bytes(), bufB.Bytes()) {
			t.Fatalf("GenerateUVChecker(%s) PNG output is not byte-identical across repeated calls", typ)
		}
	}
}

func TestUVCheckerValidation(t *testing.T) {
	cases := []struct {
		name string
		opts UVCheckerOptions
	}{
		{"invalid type", UVCheckerOptions{Type: "bogus", Size: 256, Tiles: 8, Subtiles: 4}},
		{"size too small", UVCheckerOptions{Type: UVCheckerColorGrid, Size: 32, Tiles: 8, Subtiles: 4}},
		{"size too large", UVCheckerOptions{Type: UVCheckerColorGrid, Size: 8192, Tiles: 8, Subtiles: 4}},
		{"tiles too small", UVCheckerOptions{Type: UVCheckerColorGrid, Size: 256, Tiles: 1, Subtiles: 4}},
		{"tiles too large", UVCheckerOptions{Type: UVCheckerColorGrid, Size: 256, Tiles: 64, Subtiles: 4}},
		{"subtiles too large", UVCheckerOptions{Type: UVCheckerColorGrid, Size: 256, Tiles: 8, Subtiles: 16}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GenerateUVChecker(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
