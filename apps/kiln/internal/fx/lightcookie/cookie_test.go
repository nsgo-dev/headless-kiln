package lightcookie

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func spotOpts(preset string, size int, seed int64) Options {
	return Options{Preset: preset, Kind: KindSpot, Size: size, Seed: seed, Border: DefaultBorder}
}

func TestCookiePresetsDeterministic(t *testing.T) {
	seeded := map[string]bool{"foliage": true, "caustics": true, "stained-glass": true}
	for _, name := range Presets() {
		for _, kind := range []string{KindSpot, KindPoint} {
			opts := Options{Preset: name, Kind: kind, Size: 24, Seed: 7, Border: DefaultBorder, Softness: 0.2}
			a, err := Generate(opts)
			if err != nil {
				t.Fatalf("%s %s: %v", name, kind, err)
			}
			b, _ := Generate(opts)
			if !bytes.Equal(pixels(a), pixels(b)) {
				t.Fatalf("%s %s: two runs with one seed differ", name, kind)
			}
			if a.Mean <= 0.01 || a.Mean >= 0.99 {
				t.Errorf("%s %s: mean transmittance %.3f, want a pattern", name, kind, a.Mean)
			}
			opts.Seed = 8
			c, _ := Generate(opts)
			if differ := !bytes.Equal(pixels(a), pixels(c)); differ != seeded[name] {
				t.Errorf("%s %s: another seed changes the cookie = %v, want %v", name, kind, differ, seeded[name])
			}
		}
	}
}

func pixels(c *Cookie) []byte {
	if c.Spot != nil {
		return c.Spot.Pix
	}
	var out []byte
	for _, n := range mediatexdelight.CubeFaceNames() {
		out = append(out, c.Faces[n].Pix...)
	}
	return out
}

func TestSpotCookieBlackBorder(t *testing.T) {
	for _, name := range Presets() {
		for _, border := range []int{1, 3} {
			opts := spotOpts(name, 40, 1)
			opts.Border = border
			opts.Softness = 1
			c, err := Generate(opts)
			if err != nil {
				t.Fatal(err)
			}
			if b := c.Spot.Bounds(); b.Dx() != 40 || b.Dy() != 40 {
				t.Fatalf("%s: size %v, want 40x40", name, b)
			}
			for y := range 40 {
				for x := range 40 {
					if x >= border && y >= border && x < 40-border && y < 40-border {
						continue
					}
					o := c.Spot.PixOffset(x, y)
					if px := c.Spot.Pix[o : o+4]; px[0]|px[1]|px[2] != 0 || px[3] != 255 {
						t.Fatalf("%s border %d: pixel (%d,%d) = %v, want black", name, border, x, y, px)
					}
				}
			}
		}
	}
	if _, err := Generate(Options{Preset: "window", Kind: KindSpot, Size: 32, Border: 0}); err == nil {
		t.Fatal("border 0 accepted")
	}
}

// TestPointCookieSeams checks that texels meeting across a cube edge agree as well as neighbouring texels inside a face do, which a misoriented face would break.
func TestPointCookieSeams(t *testing.T) {
	// Patterns smooth at the texel scale keep a rotated face well above this bound (checked by rotating px a quarter turn).
	const n = 64
	for _, name := range Presets() {
		c, err := Generate(Options{Preset: name, Kind: KindPoint, Size: n, Seed: 3, Softness: 1, Count: 2})
		if err != nil {
			t.Fatal(err)
		}
		edge, inner := seamDiffs(c.Faces, n)
		if edge > 1.75*inner+0.01 {
			t.Errorf("%s: mean difference across cube edges %.4f, inside faces %.4f", name, edge, inner)
		}
	}
}

func seamDiffs(faces map[string]*image.NRGBA, n int) (edge, inner float64) {
	diff := func(a, b []uint8) float64 {
		m := 0.0
		for k := range 3 {
			m = math.Max(m, math.Abs(float64(a[k])-float64(b[k]))/255)
		}
		return m
	}
	at := func(face string, x, y int) []uint8 {
		img := faces[face]
		o := img.PixOffset(x, y)
		return img.Pix[o : o+4]
	}
	var edgeSum, innerSum float64
	var edgeN, innerN int
	step := 1 / float64(n)
	for _, face := range mediatexdelight.CubeFaceNames() {
		for i := range n {
			for side := range 4 {
				x, y := i, 0
				switch side {
				case 1:
					x, y = i, n-1
				case 2:
					x, y = 0, i
				case 3:
					x, y = n-1, i
				}
				u := (float64(x)+0.5)*2*step - 1
				v := (float64(y)+0.5)*2*step - 1
				// Step one texel across the edge and find the texel there.
				switch side {
				case 0:
					v -= 2 * step
				case 1:
					v += 2 * step
				case 2:
					u -= 2 * step
				case 3:
					u += 2 * step
				}
				dx, dy, dz := mediatexdelight.CubeFaceDir(face, u, v)
				other, ou, ov := mediatexdelight.CubeDirFace(dx, dy, dz)
				if other == face {
					panic("step did not leave the face")
				}
				ox := min(n-1, max(0, int((ou+1)/2*float64(n))))
				oy := min(n-1, max(0, int((ov+1)/2*float64(n))))
				edgeSum += diff(at(face, x, y), at(other, ox, oy))
				edgeN++
			}
		}
		for y := range n {
			for x := 1; x < n; x++ {
				innerSum += diff(at(face, x, y), at(face, x-1, y)) + diff(at(face, y, x), at(face, y, x-1))
				innerN += 2
			}
		}
	}
	return edgeSum / float64(edgeN), innerSum / float64(innerN)
}

func TestWriteCookieLayouts(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		layout string
		w, h   int
		files  int
	}{
		{"hcross", 64, 48, 1}, {"vcross", 48, 64, 1}, {"strip", 96, 16, 1}, {"faces", 16, 16, 6},
	} {
		path := filepath.Join(dir, tc.layout+".png")
		if tc.layout == "faces" {
			path = filepath.Join(dir, "faces")
		}
		rep, err := WriteCookie(Options{Preset: "stained-glass", Kind: KindPoint, Size: 16, Seed: 1}, path, tc.layout, "lamp")
		if err != nil {
			t.Fatal(err)
		}
		if rep.Width != tc.w || rep.Height != tc.h || len(rep.Files) != tc.files || !rep.Color {
			t.Fatalf("%s: report %+v", tc.layout, rep)
		}
		for _, f := range rep.Files {
			if _, err := os.Stat(f); err != nil {
				t.Fatal(err)
			}
		}
	}
	if filepath.Base(mustWrite(t, dir)) != "spot.png" {
		t.Fatal("spot cookie written elsewhere")
	}
}

func mustWrite(t *testing.T, dir string) string {
	rep, err := WriteCookie(spotOpts("window", 32, 0), filepath.Join(dir, "spot.png"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rows != 3 || rep.Count != 2 || rep.Border != DefaultBorder || rep.ColorSpace != "srgb" {
		t.Fatalf("report %+v", rep)
	}
	return rep.Files[0]
}

func TestGenerateRejects(t *testing.T) {
	for _, o := range []Options{
		{Preset: "nope", Kind: KindSpot, Size: 32, Border: 1},
		{Preset: "fan", Kind: "area", Size: 32, Border: 1},
		{Preset: "fan", Kind: KindSpot, Size: 8, Border: 1},
		{Preset: "fan", Kind: KindSpot, Size: 32, Border: 1, Softness: 2},
		{Preset: "fan", Kind: KindSpot, Size: 32, Border: 1, Softness: math.NaN()},
		{Preset: "fan", Kind: KindSpot, Size: 32, Border: 16},
		{Preset: "fan", Kind: KindSpot, Size: 32, Border: 1, Count: -1},
	} {
		if _, err := Generate(o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}
