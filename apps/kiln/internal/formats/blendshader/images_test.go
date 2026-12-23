package blendshader

import (
	"compress/gzip"
	"encoding/json"
	"image"
	"math"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// imagesDir holds the image fixtures testdata/gen/make_image_fixtures.py builds.
const imagesDir = "testdata/images/"

// imagesFixture reads images_b52.blend and what Cycles bakes of its materials.
func imagesFixture(t *testing.T) (*blend.Scene, goldenFile) {
	t.Helper()
	data, err := os.ReadFile(imagesDir + "images_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(imagesDir + "golden.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.NewDecoder(zr).Decode(&g); err != nil {
		t.Fatal(err)
	}
	return sc, g
}

// decodeFixtureImage decodes a packed image, or reads the image's file beside the fixture.
func decodeFixtureImage(img *blend.Image) (image.Image, error) {
	if img.Packed != nil {
		return decodePacked(img)
	}
	rel, ok := strings.CutPrefix(img.Path, "//")
	if !ok {
		return nil, nil
	}
	f, err := os.Open(path.Join(imagesDir, rel))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pix, _, err := image.Decode(f)
	return pix, err
}

// TestImageBakesMatchCycles bakes each material of the image fixture and compares it with Cycles, texel by texel, in the encoding glTF stores the map in: a two-tile UDIM image, each tile baked on its own; an image sequence at the scene's frame, cycling and held; blank, UV grid and colour grid images Blender generates, in bytes and in float; a Non-Color normal map; an image read in each of the colour spaces kiln converts; and an image of varying alpha read with each alpha mode. Every bake's mean error must stay within 1/255.
func TestImageBakesMatchCycles(t *testing.T) {
	sc, g := imagesFixture(t)
	objects := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		objects[o.Name] = o
	}
	for _, c := range g.Cases {
		if len(c.Bakes) == 0 {
			continue
		}
		t.Run(c.Object, func(t *testing.T) {
			o := objects[c.Object]
			if o == nil || o.Mesh == nil || len(o.Materials) == 0 || o.Materials[0] == nil {
				t.Fatalf("object %s with a material missing", c.Object)
			}
			sh := Compile(o.Materials[0], Options{Image: decodeFixtureImage, Frame: int(math.Floor(sc.Frame)), FrameStart: sc.FrameStart, FrameEnd: sc.FrameEnd, Warn: func(kind, detail string) { t.Logf("%s: %s", kind, detail) }})
			surf := &Surface{Name: o.Name, Mesh: o.Mesh, Normals: o.Mesh.CornerNormals(sc.Version), World: o.World, Slots: 1, Tangents: testTangents, Object: o, Rays: testRays}
			var varying [numChannels]bool
			for i := range varying {
				varying[i] = true
			}
			tiles := []int{0}
			if sh.UDIM() {
				tiles = []int{1001, 1002}
			}
			var bakes []*baked
			for _, tile := range tiles {
				b := sh.bakeTile(surf, c.Width, c.Height, varying, [numChannels]*Map{}, tile)
				if b == nil {
					t.Fatalf("tile %d: nothing baked", tile)
				}
				bakes = append(bakes, b)
			}
			// Where an image is wholly transparent kiln's bake leaves the colour black, which glTF never shows; and a colour grid is drawn without its labels.
			skip := make([]bool, c.Width*c.Height)
			for _, gb := range c.Bakes {
				for i, v := range gb.Texels {
					skip[i] = skip[i] || (gb.Input == "Alpha" && v != nil && v[0] == 0)
				}
			}
			if strings.HasPrefix(c.Object, "gen_color") {
				for i, m := range cycleLabels(c.Bakes[0].Texels, c.Width, c.Height) {
					skip[i] = skip[i] || m
				}
			}
			for _, gb := range c.Bakes {
				name := gb.Kind + " " + gb.Input
				read := gb
				if gb.Input == "Alpha" {
					read.Kind = "alpha"
				}
				color := gb.Type == "RGBA"
				var sum, worst float64
				n := 0
				for y := range c.Height {
					for x := range c.Width {
						want := gb.Texels[y*c.Width+x]
						i := (c.Height-1-y)*c.Width + x
						if want == nil || (skip[y*c.Width+x] && gb.Input != "Alpha") {
							continue
						}
						for _, b := range bakes {
							if !b.covered[i] {
								continue
							}
							got := kilnTexel(b, read, i)
							k := 3
							if read.Kind == "alpha" {
								k = 1
							}
							for j := range k {
								gv, wv := got[j], want[j]
								if color {
									gv, wv = encodeSRGB(gv), encodeSRGB(wv)
								}
								d := math.Abs(float64(gv - wv))
								sum += d
								worst = max(worst, d)
								n++
							}
						}
					}
				}
				if n == 0 {
					t.Errorf("%s: no texel both baked", name)
					continue
				}
				mean := sum / float64(n)
				t.Logf("%s: mean error %.5f (%.2f/255), max %.4f over %d values", name, mean, mean*255, worst, n)
				if mean > 1.0/255 {
					t.Errorf("%s: mean error %.2f/255 exceeds 1/255 (max %.4f)", name, mean*255, worst)
				}
			}
		})
	}
}

// cycleLabels marks the texels of a colour grid's bake within 3 of one whose channels are all near black or all near white, as the letters and numbers Blender writes in its squares are and none of the grid's own colours is.
func cycleLabels(texels [][]float32, w, h int) []bool {
	lo, hi := srgbToLinear(16.0/255), srgbToLinear(239.0/255)
	mask := make([]bool, w*h)
	for i, c := range texels {
		if c == nil || !((c[0] < lo && c[1] < lo && c[2] < lo) || (c[0] > hi && c[1] > hi && c[2] > hi)) {
			continue
		}
		x, y := i%w, i/w
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				if u, v := x+dx, y+dy; u >= 0 && v >= 0 && u < w && v < h {
					mask[v*w+u] = true
				}
			}
		}
	}
	return mask
}
