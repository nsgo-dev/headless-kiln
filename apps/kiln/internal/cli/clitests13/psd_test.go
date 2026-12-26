package clitests13

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ora/oratest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/psd/psdtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2danim/rig2danimtest"
)

// heroOrder is the hero's parts, back to front.
var heroOrder = []string{"cape", "arm_far", "leg_far", "hair", "torso", "head", "leg_near", "arm_near", "hand_near"}

// opaqueBounds is the rectangle of img's pixels with alpha.
func opaqueBounds(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if img.NRGBAAt(x, y).A > 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// heroPSD draws the layered hero as a Photoshop file: each part a layer cropped to its pixels, raw and PackBits in turn, the far arm and leg in a "far side" group, the head with a Unicode name, a hidden sketch of the whole figure, an [ignore]d note and the merged composite.
func heroPSD(scale float64) []byte {
	parts := rig2danimtest.Parts(scale)
	b := parts[0].Image.Bounds()
	merged := image.NewNRGBA(b)
	sketch := image.NewNRGBA(b)
	var layers []psdtest.Layer
	var far []psdtest.Layer
	for i, p := range parts {
		r := opaqueBounds(p.Image)
		l := psdtest.Layer{Name: p.Name, Left: r.Min.X, Top: r.Min.Y, Image: p.Image.SubImage(r), Opacity: 255, RLE: i%2 == 1}
		if p.Name == "head" {
			l.Name, l.Unicode = "h?ad", "head"
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if c := p.Image.NRGBAAt(x, y); c.A > 0 {
					merged.SetNRGBA(x, y, c)
					c.A = 255
					sketch.SetNRGBA(x, y, c)
				}
			}
		}
		switch p.Name {
		case "arm_far", "leg_far":
			far = append(far, l)
			if p.Name == "leg_far" {
				layers = append(layers, psdtest.Group("far side", false, 255, far...)...)
			}
		default:
			layers = append(layers, l)
		}
	}
	layers = append(layers, psdtest.Layer{Name: "sketch", Image: sketch, Opacity: 80, Hidden: true, RLE: true})
	layers = append(layers, psdtest.Layer{Name: "notes [ignore]", Left: 1, Top: 1, Image: sketch.SubImage(image.Rect(1, 1, 5, 5)), Opacity: 255})
	comp := image.NewNRGBA(b)
	for i := range comp.Pix {
		comp.Pix[i] = 255
	}
	for i := 0; i < len(merged.Pix); i += 4 {
		if merged.Pix[i+3] > 0 {
			copy(comp.Pix[i:i+4], merged.Pix[i:i+4])
		}
	}
	return psdtest.Encode(psdtest.File{Width: b.Dx(), Height: b.Dy(), Layers: layers, Composite: comp, CompositeRLE: true})
}

// heroORA draws the hero as an OpenRaster file with the same layers, the far side a stack.
func heroORA(t *testing.T) []byte {
	var top []oratest.Node
	var far []oratest.Node
	for _, p := range rig2danimtest.Parts(1) {
		r := opaqueBounds(p.Image)
		n := oratest.Node{Name: p.Name, X: r.Min.X, Y: r.Min.Y, Image: p.Image.SubImage(r)}
		switch p.Name {
		case "arm_far":
			far = append(far, n)
		case "leg_far":
			top = append(top, oratest.Node{Name: "far side", Stack: true, Children: []oratest.Node{n, far[0]}})
		default:
			top = append(top, n)
		}
	}
	slices.Reverse(top)
	data, err := oratest.Encode(rig2danimtest.W, rig2danimtest.H, top, nil)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func runPsd(t *testing.T, args ...string) clidraw.PsdResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"psd"}, args...), "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("psd %v: exit %d: %s %s", args, code, stdout, stderr)
	}
	var doc clidraw.PsdResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func readPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	n, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("%s decodes as %T", path, img)
	}
	return n
}

// TestPsdHero imports the layered hero into an atlas NSGo Game reads, each layer trimmed to its exact pixels at its place on the canvas, then rigs and animates it from the same file with kiln rig2d and packs it with kiln texatlas.
func TestPsdHero(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.psd")
	if err := os.WriteFile(in, heroPSD(1), 0o644); err != nil {
		t.Fatal(err)
	}
	sheet, layout := filepath.Join(dir, "out", "hero.png"), filepath.Join(dir, "out", "layout.skeleton.yaml")
	doc := runPsd(t, in, "-o", sheet, "-atlas-format", "phaser", "-groups", "flatten", "-rig2d", layout)
	var names []string
	for _, s := range doc.Sprites {
		names = append(names, s.Name)
	}
	if !reflect.DeepEqual(names, heroOrder) {
		t.Fatalf("sprites %v", names)
	}
	wantSkipped := []string{"sketch: hidden", "notes: [ignore]"}
	var skipped []string
	for _, s := range doc.Skipped {
		skipped = append(skipped, s.Layer+": "+s.Reason)
	}
	if !reflect.DeepEqual(skipped, wantSkipped) || doc.Format != "psd" || doc.Depth != 8 || doc.ColorMode != "rgb" || doc.Width != heroW || doc.Height != heroH || doc.Layers != 12 {
		t.Fatalf("skipped %v, %s %d-bit %s %dx%d, %d layers", skipped, doc.Format, doc.Depth, doc.ColorMode, doc.Width, doc.Height, doc.Layers)
	}
	if doc.Atlas != filepath.Join(dir, "out", "hero.json") || doc.Rig2d != layout {
		t.Fatalf("atlas %s rig2d %s", doc.Atlas, doc.Rig2d)
	}

	// Every sprite's pixels and place are the part's, read back through NSGo Game's atlas loader.
	pngData, err := os.ReadFile(sheet)
	if err != nil {
		t.Fatal(err)
	}
	atlasData, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	at := clitest3.LoadAtlas(t, pngData, atlasData)
	page := readPNG(t, sheet)
	parts := rig2danimtest.Parts(1)
	for i, s := range doc.Sprites {
		want := opaqueBounds(parts[i].Image)
		if image.Rect(s.X, s.Y, s.X+s.W, s.Y+s.H) != want {
			t.Fatalf("%s at %d,%d %dx%d, want %v", s.Name, s.X, s.Y, s.W, s.H, want)
		}
		fr, ok := at.Frames[s.Name]
		if !ok || fr.OffsetX != float32(s.X) || fr.OffsetY != float32(s.Y) || fr.Width != heroW || fr.Height != heroH || fr.W != float32(s.W) {
			t.Fatalf("%s frame %+v", s.Name, fr)
		}
		for y := range s.H {
			for x := range s.W {
				if g, w := page.NRGBAAt(s.Frame.X+x, s.Frame.Y+y), parts[i].Image.NRGBAAt(s.X+x, s.Y+y); g != w {
					t.Fatalf("%s pixel (%d,%d) %v, want %v", s.Name, x, y, g, w)
				}
			}
		}
	}

	// A second run writes the same bytes.
	sheet2 := filepath.Join(dir, "again", "hero.png")
	runPsd(t, in, "-o", sheet2, "-atlas-format", "phaser", "-groups", "flatten")
	for _, pair := range [][2]string{{sheet, sheet2}, {doc.Atlas, strings.TrimSuffix(sheet2, ".png") + ".json"}} {
		a, _ := os.ReadFile(pair[0])
		b, _ := os.ReadFile(pair[1])
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatalf("%s and %s differ", pair[0], pair[1])
		}
	}

	// kiln rig2d reads the same parts from the file, with the hero's skeleton and with the -rig2d layout.
	skel := filepath.Join(dir, "hero.skeleton.yaml")
	if err := os.WriteFile(skel, []byte(rig2danimtest.SkeletonYAML(1)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		skeleton string
		bones    int
		extra    []string
	}{
		{skel, 21, []string{"-clips", "walk", "-sheet"}},
		{layout, len(heroOrder) + 1, nil},
	} {
		args := append([]string{"rig2d", "-in", in, "-groups", "flatten", "-skeleton", c.skeleton, "-o", filepath.Join(dir, strings.TrimSuffix("rig-"+filepath.Base(c.skeleton), ".yaml")), "-engine", "spine,nsgo", "-json"}, c.extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("rig2d %v: exit %d: %s %s", c.skeleton, code, stdout, stderr)
		}
		var rd clidraw.Rig2dResult
		if err := json.Unmarshal([]byte(stdout), &rd); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range rd.Parts {
			got = append(got, p.Name)
		}
		if rd.Bones != c.bones || !reflect.DeepEqual(got, heroOrder) {
			t.Fatalf("rig2d %s: %d bones, parts %v", c.skeleton, rd.Bones, got)
		}
	}
	sk, err := os.ReadFile(layout)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := rig2d.ParseSkeleton(sk)
	if err != nil {
		t.Fatal(err)
	}
	if b := parsed.Bones[6]; b.Name != "head" || b.Head != [2]float64{float64(doc.Sprites[5].X) + float64(doc.Sprites[5].W)/2, float64(doc.Sprites[5].Y) + float64(doc.Sprites[5].H)/2} {
		t.Errorf("head bone %+v, sprite %+v", b, doc.Sprites[5])
	}

	// kiln texatlas packs the file's sprites by name under the file's, trimmed to their place on the canvas.
	code, stdout, stderr := clitest1.RunCapture(t, "texatlas", "-out-dir", filepath.Join(dir, "atlas"), "-groups", "flatten", in, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texatlas: exit %d: %s %s", code, stdout, stderr)
	}
	var ta clitintmask.TexatlasResult
	if err := json.Unmarshal([]byte(stdout), &ta); err != nil {
		t.Fatal(err)
	}
	if ta.Count != len(heroOrder) {
		t.Fatalf("texatlas packed %d sprites", ta.Count)
	}
	for _, e := range ta.Sprites {
		i := slices.Index(heroOrder, strings.TrimPrefix(e.Name, "hero/"))
		if i < 0 {
			t.Fatalf("texatlas sprite %q", e.Name)
		}
		s := doc.Sprites[i]
		if e.SpriteSourceSize.X != s.X || e.SpriteSourceSize.Y != s.Y || e.SpriteSourceSize.W != s.W || e.SourceSize.W != heroW {
			t.Fatalf("texatlas %s %+v, sprite %+v", e.Name, e, s.Sprite)
		}
	}
}

const (
	heroW = rig2danimtest.W
	heroH = rig2danimtest.H
)

// TestPsdGroups merges the far side group into one part by default and reads the OpenRaster version of the hero into the same sprites.
func TestPsdGroups(t *testing.T) {
	dir := t.TempDir()
	in, oraIn := filepath.Join(dir, "hero.psd"), filepath.Join(dir, "hero.ora")
	if err := os.WriteFile(in, heroPSD(1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oraIn, heroORA(t), 0o644); err != nil {
		t.Fatal(err)
	}
	parts := runPsd(t, in, "-o", filepath.Join(dir, "parts.png"))
	orap := runPsd(t, oraIn, "-o", filepath.Join(dir, "ora.png"))
	for _, d := range []clidraw.PsdResult{parts, orap} {
		var names []string
		for _, s := range d.Sprites {
			names = append(names, s.Name)
		}
		if want := []string{"cape", "far side", "hair", "torso", "head", "leg_near", "arm_near", "hand_near"}; !reflect.DeepEqual(names, want) {
			t.Fatalf("%s sprites %v", d.Format, names)
		}
		if far := d.Sprites[1]; far.Merged != 2 || far.Layer != "far side" {
			t.Fatalf("%s far side %+v", d.Format, far.Sprite)
		}
	}
	for i := range parts.Sprites {
		a, b := parts.Sprites[i], orap.Sprites[i]
		if a.X != b.X || a.Y != b.Y || a.W != b.W || a.H != b.H {
			t.Errorf("%s: psd at %d,%d %dx%d, ora at %d,%d %dx%d", a.Name, a.X, a.Y, a.W, a.H, b.X, b.Y, b.W, b.H)
		}
	}
	if orap.Format != "ora" || orap.Depth != 0 {
		t.Errorf("ora result %s depth %d", orap.Format, orap.Depth)
	}
	// The sheets hold the same pixels in the same places.
	if a, b := readPNG(t, parts.Sheet), readPNG(t, orap.Sheet); !bytes.Equal(a.Pix, b.Pix) {
		t.Error("the psd and ora sheets differ")
	}

	// Kept hidden layers become sprites; skins name sprites after their group.
	keep := runPsd(t, in, "-o", filepath.Join(dir, "keep.png"), "-hidden", "keep", "-groups", "skins")
	var names []string
	for _, s := range keep.Sprites {
		names = append(names, s.Name)
	}
	if !slices.Contains(names, "sketch") || !slices.Contains(names, "far side/arm_far") {
		t.Fatalf("kept sprites %v", names)
	}
}

func TestPsdUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.psd")
	if err := os.WriteFile(in, heroPSD(1), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"psd", filepath.Join(dir, "hero.png")},
		{"psd", in, "-groups", "folders"},
		{"psd", in, "-hidden", "show"},
		{"psd", in, "-atlas-format", "bogus"},
		{"psd", in, "-o", in},
		{"rig2d", "-in", in, "-frame", "1"},
	} {
		code, stdout, _ := clitest1.RunCapture(t, append(args, "-json")...)
		var env clicore.JSONResult
		if code != clicore.ExitUsage || json.Unmarshal([]byte(stdout), &env) != nil || env.OK {
			t.Errorf("%v: exit %d %s", args, code, stdout)
		}
	}
	bad := filepath.Join(dir, "bad.psd")
	if err := os.WriteFile(bad, []byte("8BPS\x00\x01"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "psd", bad, "-json"); code != clicore.ExitFailed || !strings.Contains(stdout, "psd:") {
		t.Errorf("damaged file: exit %d %s", code, stdout)
	}
}
