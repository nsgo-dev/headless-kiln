package blend

import (
	"compress/gzip"
	"encoding/json"
	"image"
	"image/color"
	_ "image/png"
	"math"
	"os"
	"strings"
	"testing"
)

// imageFixtures holds the image fixtures ../blendshader/testdata/gen/make_image_fixtures.py builds, beside the shader fixtures that bake them.
const imageFixtures = "../blendshader/testdata/images/"

// readImageFixture reads every image data-block of images_b52.blend in imageFixtures: the images by name, and why ReadImage turned down those it did.
func readImageFixture(t *testing.T) (map[string]*Image, map[string]string) {
	t.Helper()
	data, err := os.ReadFile(imageFixtures + "images_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	imgs, why := map[string]*Image{}, map[string]string{}
	for _, b := range f.BlocksByCode(IDCode("IM")) {
		v := f.View(b)
		img, reason := ReadImage(v)
		if img == nil {
			why[v.IDName()] = reason
			continue
		}
		imgs[img.Name] = img
	}
	return imgs, why
}

// TestReadImageSources reads a UDIM image of two tiles, an image sequence, each kind of generated image, packed images in several colour spaces and alpha modes, and a movie, which is turned down.
func TestReadImageSources(t *testing.T) {
	imgs, why := readImageFixture(t)
	get := func(name string) *Image {
		img := imgs[name]
		if img == nil {
			t.Fatalf("image %s missing (%q)", name, why[name])
		}
		return img
	}

	udim := get("udim")
	if udim.Source != "tiled" || udim.Path != "//udim.<UDIM>.png" || len(udim.Tiles) != 2 || udim.Tiles[0] != 1001 || udim.Tiles[1] != 1002 {
		t.Errorf("udim: source %s, path %q, tiles %v", udim.Source, udim.Path, udim.Tiles)
	}
	if tile := udim.TileImage(1002); tile == nil || tile.Path != "//udim.1002.png" || tile.Name != "udim.1002.png" || tile.Tile != 1002 || tile.Source != "file" {
		t.Errorf("udim tile 1002: %+v", tile)
	}
	if udim.TileImage(1011) != nil {
		t.Error("udim has no tile 1011")
	}
	if a, b := udim.TileImage(1001).Key(), udim.TileImage(1002).Key(); a == b {
		t.Errorf("tiles share the key %s", a)
	}

	seq := get("seq")
	if seq.Source != "sequence" || seq.Path != "//seq.001.png" {
		t.Errorf("seq: source %s, path %q", seq.Source, seq.Path)
	}
	if fr := seq.FrameImage(3); fr.Path != "//seq.003.png" || fr.Name != "seq.003.png" || fr.Frame != 3 {
		t.Errorf("seq frame 3: path %q, name %q, frame %d", fr.Path, fr.Name, fr.Frame)
	}
	if fr := seq.FrameImage(12); fr.Path != "//seq.012.png" {
		t.Errorf("seq frame 12: path %q", fr.Path)
	}

	for name, want := range map[string]Generated{
		"gen_blank":   {Kind: "blank", Width: 16, Height: 8, Color: [4]float32{0.9, 0.3, 0.1, 1}},
		"gen_uv":      {Kind: "uv_grid", Width: 100, Height: 70},
		"gen_color":   {Kind: "color_grid", Width: 256, Height: 128},
		"gen_blank_f": {Kind: "blank", Width: 16, Height: 8, Float: true, Color: [4]float32{0.9, 0.3, 0.1, 1}},
		"gen_uv_f":    {Kind: "uv_grid", Width: 64, Height: 48, Float: true},
		"gen_color_f": {Kind: "color_grid", Width: 128, Height: 64, Float: true},
	} {
		g := get(name).Generated
		if g == nil {
			t.Errorf("%s: not generated", name)
			continue
		}
		got := *g
		if want.Kind != "blank" {
			got.Color = [4]float32{}
		}
		for i := range got.Color {
			got.Color[i] = float32(math.Round(float64(got.Color[i])*1e4) / 1e4)
		}
		if got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}

	for name, want := range map[string][2]string{
		"normal_map": {"Non-Color", "straight"}, "cs_rec2020": {"Linear Rec.2020", "straight"}, "cs_acescg": {"ACEScg", "straight"},
		"alpha_premul": {"sRGB", "premul"}, "alpha_packed": {"sRGB", "channel_packed"}, "alpha_none": {"sRGB", "none"},
	} {
		img := get(name)
		if img.Packed == nil || img.ColorSpace != want[0] || img.AlphaMode != want[1] {
			t.Errorf("%s: packed %d bytes, colour space %q, alpha %q; want %v", name, len(img.Packed), img.ColorSpace, img.AlphaMode, want)
		}
	}

	if r := why["movie"]; !strings.Contains(r, "movie") {
		t.Errorf("movie: read, or turned down for %q", r)
	}
}

// imageGolden is the part of the image fixtures' golden.json.gz this package reads: the pixels Blender's Python API gives each float generated image, rows bottom up.
type imageGolden struct {
	Generated map[string]struct {
		Width  int       `json:"width"`
		Height int       `json:"height"`
		Pixels []float32 `json:"pixels"`
	} `json:"generated"`
}

// labelMask marks the pixels within 3 of a pixel all of whose channels are below lo or above hi: the black and white letters and numbers Blender writes in a colour grid, which Pixels does not draw. The grid's own colours always keep a channel between them.
func labelMask(w, h int, at func(x, y int) [3]float64, lo, hi float64) []bool {
	text := make([]bool, w*h)
	for y := range h {
		for x := range w {
			c := at(x, y)
			text[y*w+x] = (c[0] < lo && c[1] < lo && c[2] < lo) || (c[0] > hi && c[1] > hi && c[2] > hi)
		}
	}
	mask := make([]bool, w*h)
	for y := range h {
		for x := range w {
			if !text[y*w+x] {
				continue
			}
			for dy := -3; dy <= 3; dy++ {
				for dx := -3; dx <= 3; dx++ {
					if u, v := x+dx, y+dy; u >= 0 && v >= 0 && u < w && v < h {
						mask[v*w+u] = true
					}
				}
			}
		}
	}
	return mask
}

// TestGeneratedMatchesBlender draws each generated image of the fixture and compares it with Blender's: byte images with the PNG Blender saves of them, float images with the pixels its Python API gives, every channel within 1/255, except, in a colour grid, the letters and numbers Blender writes in its squares.
func TestGeneratedMatchesBlender(t *testing.T) {
	imgs, _ := readImageFixture(t)
	f, err := os.Open(imageFixtures + "golden.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var g imageGolden
	if err := json.NewDecoder(zr).Decode(&g); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gen_blank", "gen_uv", "gen_color", "gen_blank_f", "gen_uv_f", "gen_color_f"} {
		t.Run(name, func(t *testing.T) {
			gen := imgs[name].Generated
			pix := gen.Pixels()
			if pix == nil || pix.Bounds() != image.Rect(0, 0, gen.Width, gen.Height) {
				t.Fatalf("drew %v", pix)
			}
			w, h := gen.Width, gen.Height
			// want is Blender's pixel x, y, top row first, in the scale tol is of.
			var want func(x, y int) [4]float64
			var got func(x, y int) [4]float64
			var tol, lo, hi float64
			if gen.Float {
				gg := g.Generated[name]
				if gg.Width != w || gg.Height != h {
					t.Fatalf("golden is %dx%d", gg.Width, gg.Height)
				}
				want = func(x, y int) [4]float64 {
					p := gg.Pixels[((h-1-y)*w+x)*4:]
					return [4]float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(p[3])}
				}
				fi := pix.(*FloatImage)
				got = func(x, y int) [4]float64 {
					p := fi.Pix[(y*w+x)*4:]
					return [4]float64{float64(p[0]), float64(p[1]), float64(p[2]), float64(p[3])}
				}
				tol, lo, hi = 1.0/255, float64(srgbDecode(16.0/255)), float64(srgbDecode(239.0/255))
			} else {
				file, err := os.Open(imageFixtures + "saved/" + name + ".png")
				if err != nil {
					t.Fatal(err)
				}
				saved, _, err := image.Decode(file)
				file.Close()
				if err != nil {
					t.Fatal(err)
				}
				byteAt := func(m image.Image) func(x, y int) [4]float64 {
					return func(x, y int) [4]float64 {
						c := color.NRGBAModel.Convert(m.At(x, y)).(color.NRGBA)
						return [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
					}
				}
				want, got, tol, lo, hi = byteAt(saved), byteAt(pix), 1, 16, 239
			}
			var mask []bool
			if gen.Kind == "color_grid" {
				mask = labelMask(w, h, func(x, y int) [3]float64 { c := want(x, y); return [3]float64{c[0], c[1], c[2]} }, lo, hi)
			}
			bad, masked, worst := 0, 0, 0.0
			for y := range h {
				for x := range w {
					if mask != nil && mask[y*w+x] {
						masked++
						continue
					}
					gp, wp := got(x, y), want(x, y)
					for i := range 4 {
						d := math.Abs(gp[i] - wp[i])
						worst = max(worst, d)
						if d > tol+1e-6 {
							if bad < 5 {
								t.Errorf("pixel %d,%d: %v, want %v", x, y, gp, wp)
							}
							bad++
						}
					}
				}
			}
			t.Logf("max difference %.6g over %d pixels, %d under labels", worst, w*h-masked, masked)
			if masked*3 > w*h {
				t.Errorf("labels cover %d of %d pixels", masked, w*h)
			}
			if bad > 0 {
				t.Errorf("%d values differ by more than %g", bad, tol)
			}
		})
	}
}
