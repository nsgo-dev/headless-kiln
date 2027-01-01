package clitests14

import (
	"bytes"
	"encoding/json"
	"image"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// turn runs kiln turntable on file and returns its frames and the folder they are in.
func turn(t *testing.T, file string, args ...string) ([]*image.RGBA, string) {
	t.Helper()
	out := t.TempDir()
	args = slices.Concat([]string{"turntable", file, "-size", "64x64", "-device", "cpu", "-o", out, "-json"}, args)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
	}
	var doc cliassemble3.TurntableResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	var frames []*image.RGBA
	for _, f := range doc.Manifest.Rendered {
		frames = append(frames, clitest1.ReadPNG(t, filepath.Join(out, f.File)))
	}
	return frames, out
}

// TestPathTracedTurntable checks that a path-traced turntable turns the model on paper that stands still, writes the same bytes twice, and has a GIF whose paper does not flicker.
func TestPathTracedTurntable(t *testing.T) {
	block := filepath.Join(t.TempDir(), "block.cad.yaml")
	clitest2.WriteFile(t, block, blockCAD)
	args := []string{"-renderer", "pathtrace", "-spp", "4", "-frames", "4", "-paper", "#d8cdbd", "-gif", "-sheet=false"}
	frames, dir := turn(t, block, args...)
	again, _ := turn(t, block, args...)
	for i := range frames {
		if !bytes.Equal(frames[i].Pix, again[i].Pix) {
			t.Errorf("frame %d differs from run to run", i+1)
		}
	}
	if bytes.Equal(frames[0].Pix, frames[1].Pix) {
		t.Error("the block does not turn")
	}
	for i, f := range frames {
		for _, p := range []image.Point{{X: 1, Y: 1}, {X: 62, Y: 1}} {
			if c := f.RGBAAt(p.X, p.Y); c != frames[0].RGBAAt(p.X, p.Y) || c.R < c.G+4 || c.G < c.B+4 {
				t.Errorf("frame %d: the paper is %v at %v, want a warm beige that stands still", i+1, c, p)
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, cliassemble3.GifName))
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 4 {
		t.Fatalf("the GIF has %d frames, want 4", len(g.Image))
	}
	shown := image.NewRGBA(g.Image[0].Rect)
	var first [][4]uint8
	for i, f := range g.Image {
		for y := f.Rect.Min.Y; y < f.Rect.Max.Y; y++ {
			for x := f.Rect.Min.X; x < f.Rect.Max.X; x++ {
				if _, _, _, a := f.At(x, y).RGBA(); a > 0 {
					shown.Set(x, y, f.At(x, y))
				}
			}
		}
		for x := range 64 {
			c := shown.RGBAAt(x, 0)
			if px := [4]uint8{c.R, c.G, c.B, c.A}; i == 0 {
				first = append(first, px)
			} else if px != first[x] && frames[i].RGBAAt(x, 0) == frames[0].RGBAAt(x, 0) {
				t.Fatalf("frame %d of the GIF shows %v at %d,0, the first %v, though the picture is the same there", i+1, px, x, first[x])
			}
		}
	}
}

// TestTurntableFitsTheModel checks that every side of a model fills the frame but for the margin and stays inside it, and that -fit box leaves it smaller.
func TestTurntableFitsTheModel(t *testing.T) {
	cone := filepath.Join(t.TempDir(), "cone.cad.yaml")
	clitest2.WriteFile(t, cone, `version: 1
name: cone
parts:
  - {name: cone, primitive: cone, radius: 0.5, height: 1.2, segments: 48, move: [0, 0.6, 0]}
`)
	reach := func(args ...string) (box image.Rectangle) {
		frames, _ := turn(t, cone, slices.Concat([]string{"-frames", "3", "-transparent", "-sheet=false", "-margin", "1.1"}, args)...)
		for _, f := range frames {
			for y := range 64 {
				for x := range 64 {
					if f.RGBAAt(x, y).A > 0 {
						box = box.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
		}
		return box
	}
	model, box := reach(), reach("-fit", "box")
	if side := max(model.Dx(), model.Dy()); side < 55 || side > 61 {
		t.Errorf("the model covers %v of a 64 pixel frame, want a tenth of it left free", model)
	}
	if box.Dy() >= model.Dy() {
		t.Errorf("-fit box covers %v, no less than the model's own fit, %v", box, model)
	}
}

// TestPaper checks the colour -paper gives the floor under both renderers, and that it is refused where no floor is drawn.
func TestPaper(t *testing.T) {
	block := filepath.Join(t.TempDir(), "block.cad.yaml")
	clitest2.WriteFile(t, block, blockCAD)
	for _, args := range [][]string{{}, {"-renderer", "pathtrace", "-spp", "4"}} {
		c := shot(t, "blue", slices.Concat([]string{"render", block, "-paper", "#6080b0"}, args)...).RGBAAt(1, 1)
		if c.B < c.G+15 || c.G < c.R+15 {
			t.Errorf("%v: -paper #6080b0 draws %v", args, c)
		}
	}
	scene := filepath.Join(t.TempDir(), "s.scene.yaml")
	clitest2.WriteFile(t, scene, "version: 4\nname: S\nlayers:\n  - name: main\n    objects:\n      - {id: sun, rotX: -0.9, light: {kind: directional}}\n      - {id: hero, mesh: box}\n")
	for _, args := range [][]string{
		{"render", block, "-paper", "beige"},
		{"render", block, "-paper", "#d8cdbd", "-transparent"},
		{"render", block, "-paper", "#d8cdbd", "-studio-floor=false"},
		{"render", block, "-paper", "#d8cdbd", "-shading", "normal"},
		{"render", scene, "-preview", "-paper", "#d8cdbd"},
		{"turntable", block, "-paper", "#d8cdbd", "-transparent"},
		{"turntable", scene, "-paper", "#d8cdbd"},
		{"turntable", block, "-spp", "8"},
		{"turntable", block, "-renderer", "raytrace"},
		{"turntable", block, "-renderer", "pathtrace", "-wireframe"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-size", "32x32", "-device", "cpu", "-o", filepath.Join(t.TempDir(), "x.png"))...); code != clicore.ExitUsage || !strings.Contains(stderr, "-") {
			t.Errorf("%v: exit %d, want a usage error; stderr=%s", args, code, stderr)
		}
	}
}
