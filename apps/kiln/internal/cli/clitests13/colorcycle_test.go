package clitests13

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdco"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

var colorcycleDir = filepath.Join("clitests13", "testdata", "colorcycle")

// colorcycleRanges cycle the scene: the waterfall falls fast, the lava flows slowly to the right and the pool's ripples drift back.
var colorcycleRanges = []string{"-range", "4:9:10:fwd", "-range", "10:15:4:fwd", "-range", "18:21:3:rev"}

// colorcyclePalette is the scene's palette: cave, three rock shades, six waterfall colours (4-9), six lava colours (10-15), two moss greens and four pool ripples (18-21), all distinct.
var colorcyclePalette = []color.NRGBA{
	{0x1a, 0x1c, 0x2c, 255}, {0x33, 0x3c, 0x57, 255}, {0x56, 0x6c, 0x86, 255}, {0x94, 0xb0, 0xc2, 255},
	{0x29, 0x36, 0x6f, 255}, {0x3b, 0x5d, 0xc9, 255}, {0x41, 0xa6, 0xf6, 255}, {0x73, 0xef, 0xf7, 255}, {0xf4, 0xf4, 0xf4, 255}, {0xa6, 0xe0, 0xf5, 255},
	{0x5d, 0x27, 0x5d, 255}, {0xb1, 0x3e, 0x53, 255}, {0xef, 0x7d, 0x57, 255}, {0xff, 0xcd, 0x75, 255}, {0xff, 0xf3, 0xb0, 255}, {0xe0, 0x60, 0x40, 255},
	{0x38, 0xb7, 0x64, 255}, {0x25, 0x71, 0x79, 255},
	{0x2f, 0x4f, 0xa8, 255}, {0x4a, 0x8f, 0xd8, 255}, {0x37, 0x67, 0xb8, 255}, {0x24, 0x32, 0x6a, 255},
}

// colorcycleScene draws a 32x18 cave: a waterfall between two cliffs falling into a pool on the left, and a lava river on the right, every pixel a palette index.
func colorcycleScene() *image.Paletted {
	pal := make(color.Palette, len(colorcyclePalette))
	for i, c := range colorcyclePalette {
		pal[i] = c
	}
	const w, h = 32, 18
	img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	set := func(x, y, i int) { img.Pix[y*w+x] = uint8(i) }
	// The cliff tops: the left one from row 3, the right one from row 6, a step down at x 26.
	top := func(x int) int {
		switch {
		case x < 12:
			return 3 + x%3/2
		case x < 18:
			return 1
		case x < 26:
			return 6
		default:
			return 8
		}
	}
	// Each waterfall column starts its streak at its own phase, so the water falls in strands.
	phase := []int{0, 3, 1, 4, 2, 5}
	for y := range h {
		for x := range w {
			switch {
			case y >= 13 && x < 20:
				set(x, y, 18+(x+2*y)%4)
			case y >= 13:
				set(x, y, 10+(x+y/2)%6)
			case x >= 12 && x < 18 && y >= top(x):
				set(x, y, 4+(y+phase[x-12])%6)
			case y == top(x):
				set(x, y, 16+(x%5)/4)
			case y > top(x):
				// Mid rock with dark pits, in shadow just above the water and lava, lit where it meets the falls.
				shade := 2
				if (x*5+y*3)%7 == 0 || y >= 11 {
					shade = 1
				}
				if x == 11 || x == 18 {
					shade = 3
				}
				set(x, y, shade)
			}
		}
	}
	return img
}

// colorcycleScenePath returns the checked-in scene's path, rewriting it under -update and otherwise holding it to colorcycleScene.
func colorcycleScenePath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(colorcycleDir, "scene.png")
	want := colorcycleScene()
	if *clitest1.Update {
		if err := os.MkdirAll(colorcycleDir, 0o755); err != nil {
			t.Fatal(err)
		}
		writeSpritePNG(t, path, want)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := got.(*image.Paletted)
	if !ok || !slices.Equal(p.Pix, want.Pix) || len(p.Palette) != len(want.Palette) {
		t.Fatalf("%s is not colorcycleScene (rerun with -update)", path)
	}
	return path
}

func runColorcycle(t *testing.T, args ...string) cmdco.ColorcycleResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"colorcycle", "-json"}, args...)...)
	var doc cmdco.ColorcycleResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("colorcycle %v: %v\n%s\n%s", args, err, stdout, stderr)
	}
	if code != 0 || !doc.OK {
		t.Fatalf("colorcycle %v exited %d: %s\n%s", args, code, doc.Error, stderr)
	}
	return doc
}

func decodePNGFile(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// TestColorcycleSheet writes four frames of the scene as a 2x2 sheet with a TexturePacker atlas, holds the sheet to a golden and the atlas to the frames, and checks the warning that four frames do not loop.
func TestColorcycleSheet(t *testing.T) {
	scene := colorcycleScenePath(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "cave.png")
	doc := runColorcycle(t, append([]string{scene, "-frames", "4", "-cols", "2", "-atlas-format", "texturepacker", "-o", out}, colorcycleRanges...)...)
	// Waterfall 36 frames, lava 18, ripples 16 at 12 fps: 144 frames, 12 seconds.
	if doc.LoopFrames != 144 || doc.LoopSeconds != 12 || doc.Frames != 4 || doc.Seamless || doc.FrameDuration != 83 || doc.PaletteSize != len(colorcyclePalette) {
		t.Errorf("result %+v", doc)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != "loop-seam" {
		t.Errorf("diagnostics %+v, want one loop-seam warning", doc.Diagnostics)
	}
	var atlas struct {
		Frames map[string]struct {
			Frame    struct{ X, Y, W, H int } `json:"frame"`
			Duration int                      `json:"duration"`
		} `json:"frames"`
		Meta struct {
			Image     string `json:"image"`
			FrameTags []struct {
				Name     string `json:"name"`
				From, To int
			} `json:"frameTags"`
		} `json:"meta"`
	}
	data, err := os.ReadFile(doc.Meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &atlas); err != nil {
		t.Fatal(err)
	}
	if len(atlas.Frames) != 4 || atlas.Meta.Image != "cave.png" || len(atlas.Meta.FrameTags) != 1 || atlas.Meta.FrameTags[0].To != 3 {
		t.Fatalf("atlas %s", data)
	}
	if f := atlas.Frames["cave_004"]; f.Frame.X != 32 || f.Frame.Y != 18 || f.Frame.W != 32 || f.Duration != 83 {
		t.Errorf("frame 4 %+v", f)
	}
	sheet := decodePNGFile(t, out)
	if sheet.Bounds().Dx() != 64 || sheet.Bounds().Dy() != 36 {
		t.Fatalf("sheet %v", sheet.Bounds())
	}
	// Frame 1 is the scene as drawn.
	want := colorcycleScene()
	for y := range 18 {
		for x := range 32 {
			if got := color.NRGBAModel.Convert(sheet.At(x, y)); got != colorcyclePalette[want.Pix[y*32+x]] {
				t.Fatalf("frame 1 at %d,%d is %v, want %v", x, y, got, colorcyclePalette[want.Pix[y*32+x]])
			}
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join(colorcycleDir, "sheet.png"), sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestColorcycleGIFAndRuntime writes one blended loop as a GIF and the GPU files, decodes the GIF back to the scene's indices, and checks the runtime files against the scene.
func TestColorcycleGIFAndRuntime(t *testing.T) {
	scene := colorcycleScenePath(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "cave.gif")
	rt := filepath.Join(dir, "runtime")
	doc := runColorcycle(t, append([]string{scene, "-blend", "-o", out, "-runtime", rt}, colorcycleRanges...)...)
	if doc.Frames != 144 || !doc.Seamless || len(doc.Diagnostics) != 0 {
		t.Errorf("result frames %d seamless %v diagnostics %+v", doc.Frames, doc.Seamless, doc.Diagnostics)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	want := colorcycleScene()
	if len(g.Image) != 144 {
		t.Fatalf("%d GIF frames", len(g.Image))
	}
	distinct := map[color.Color]bool{}
	for i, fr := range g.Image {
		if !slices.Equal(fr.Pix, want.Pix) {
			t.Fatalf("GIF frame %d changed the indices", i)
		}
		for j, c := range fr.Palette[:len(colorcyclePalette)] {
			// Indices outside the ranges keep their colours in every frame.
			if (j < 4 || j == 16 || j == 17) && c != color.Color(color.RGBA(colorcyclePalette[j])) {
				t.Fatalf("GIF frame %d colour %d is %v, want %v", i, j, c, colorcyclePalette[j])
			}
			distinct[c] = true
		}
	}
	if len(distinct) <= len(colorcyclePalette) {
		t.Errorf("the blended GIF shows %d colours, no more than the palette's %d", len(distinct), len(colorcyclePalette))
	}

	if doc.RuntimeFiles == nil || doc.Runtime != filepath.Join(rt, "scene.colorcycle.json") {
		t.Fatalf("runtime %q %+v", doc.Runtime, doc.RuntimeFiles)
	}
	files := doc.RuntimeFiles
	if files.LoopSeconds != 12 || len(files.Ranges) != 3 || files.Ranges[2].Direction != "rev" || !files.Blend {
		t.Errorf("runtime %+v", files)
	}
	index := decodePNGFile(t, filepath.Join(rt, files.Index))
	for i, p := range want.Pix {
		if r, _, _, _ := index.At(i%32, i/32).RGBA(); uint8(r>>8) != p {
			t.Fatalf("index texel %d is %d, want %d", i, r>>8, p)
		}
	}
	palTex := decodePNGFile(t, filepath.Join(rt, files.Palette))
	for i, c := range colorcyclePalette {
		if got := color.NRGBAModel.Convert(palTex.At(i, 0)); got != c {
			t.Errorf("palette texel %d is %v, want %v", i, got, c)
		}
	}
	for _, name := range []string{files.WGSL, files.Godot} {
		src, err := os.ReadFile(filepath.Join(rt, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), "kiln_cycle_range(i, 18, 4, 3.0, 1, t)") || !strings.Contains(string(src), files.Index) {
			t.Errorf("%s does not cycle the ripples or name %s", name, files.Index)
		}
	}
}

// TestColorcycleRGBWithPalette renders the scene to plain RGBA, maps it back to the palette with -palette, and expects the same frames as the indexed scene.
func TestColorcycleRGBWithPalette(t *testing.T) {
	scene := colorcycleScenePath(t)
	dir := t.TempDir()
	idx := colorcycleScene()
	rgba := image.NewNRGBA(idx.Rect)
	draw.Draw(rgba, rgba.Rect, idx, image.Point{}, draw.Src)
	// A transparent corner gets the transparent entry added after the palette.
	rgba.SetNRGBA(0, 0, color.NRGBA{})
	rgbPath := filepath.Join(dir, "scene-rgb.png")
	writeSpritePNG(t, rgbPath, rgba)
	var hex bytes.Buffer
	for _, c := range colorcyclePalette {
		hex.WriteString(strings.TrimPrefix(mediacore.HexColor(color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}), "#") + "\n")
	}
	palPath := filepath.Join(dir, "cave.hex")
	if err := os.WriteFile(palPath, hex.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	a := runColorcycle(t, append([]string{scene, "-frames", "6", "-o", filepath.Join(dir, "a.png")}, colorcycleRanges...)...)
	b := runColorcycle(t, append([]string{rgbPath, "-palette", palPath, "-frames", "6", "-o", filepath.Join(dir, "b.png")}, colorcycleRanges...)...)
	if b.PaletteSize != len(colorcyclePalette)+1 {
		t.Errorf("palette %d colours, want %d with the transparent one", b.PaletteSize, len(colorcyclePalette)+1)
	}
	ia, ib := decodePNGFile(t, a.Output), decodePNGFile(t, b.Output)
	bounds := ia.Bounds()
	for y := range bounds.Dy() {
		for x := range bounds.Dx() {
			ca, cb := color.NRGBAModel.Convert(ia.At(x, y)), color.NRGBAModel.Convert(ib.At(x, y))
			if x%32 == 0 && y == 0 {
				if cb.(color.NRGBA).A != 0 {
					t.Fatalf("frame at %d: the transparent corner is %v", x/32, cb)
				}
				continue
			}
			if ca != cb {
				t.Fatalf("at %d,%d the indexed scene gives %v, the RGB one %v", x, y, ca, cb)
			}
		}
	}
}

// TestColorcycleRuntimeScene plays the -runtime WGSL in an NSGo Game scene with no game code: two cards share its material, the picture cycles with the scene time, and an object's cycle_offset shaderParam shifts its card's cycle by that many seconds.
func TestColorcycleRuntimeScene(t *testing.T) {
	scene := colorcycleScenePath(t)
	dir := t.TempDir()
	doc := runColorcycle(t, append([]string{scene, "-runtime", dir}, colorcycleRanges...)...)
	files := doc.RuntimeFiles
	if files == nil {
		t.Fatal("no runtime files")
	}
	material := fmt.Sprintf("type: material\nversion: 1\nname: Colour cycle\nshader: %s\ndoubleSided: true\nfilter: nearest\nrepeat: false\nparams:\n  float:\n    cycle_offset: 0\n    cycle_speed: 1\n  texture:\n    cycle_index: %s\n    cycle_palette: %s\n", files.WGSL, files.Index, files.Palette)
	card := func(id string, x float64) string {
		return fmt.Sprintf("      - id: %s\n        x: %g\n        rotX: 1.5707963\n        mesh: plane\n        material: cave.material.yaml\n", id, x)
	}
	sceneYAML := "version: 4\nname: Colour cycle\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 2.2\n        camera:\n          fov: 35\n          current: true\n" + card("a", -0.6) + card("b", 0.6)
	for name, data := range map[string]string{"cave.material.yaml": material, "cave.scene.yaml": sceneYAML} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, ds, err := sceneclothedit1.Load(filepath.Join(dir, "cave.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil || s == nil || s.Built == nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	// half returns the left (card a) or right (card b) half of img.
	half := func(img *image.RGBA, right bool) []byte {
		var out []byte
		for y := range img.Rect.Dy() {
			row := img.Pix[y*img.Stride:][:img.Stride]
			if right {
				out = append(out, row[img.Stride/2:]...)
			} else {
				out = append(out, row[:img.Stride/2]...)
			}
		}
		return out
	}
	cam, ok := s.Built.ActiveCamera(64.0 / 36)
	if !ok {
		t.Fatal("scene has no camera")
	}
	sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: 64, H: 36, SS: 1, MSAA: 4, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	// at renders the scene through its camera at sec seconds of scene time.
	at := func(sec float64) *image.RGBA {
		s.Built.SeekTime(time.Duration(sec * float64(time.Second)))
		img, _, err := sess.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	// Times between steps of every range (10, 4 and 3 steps a second), so float rounding cannot move a step.
	const t0, d = 0.03, 0.55
	first, later := at(t0), at(t0+d)
	if bytes.Equal(half(first, false), half(later, false)) {
		t.Fatal("the card shows the same picture at two scene times")
	}
	if err := s.Built.SetShaderParam("b", "cycle_offset", d); err != nil {
		t.Fatal(err)
	}
	shifted := at(t0)
	if !bytes.Equal(half(shifted, false), half(first, false)) {
		t.Error("card b's offset changed card a")
	}
	if !bytes.Equal(half(shifted, true), half(later, true)) {
		t.Errorf("card b offset by %g s at %g s does not show its picture at %g s", d, t0, t0+d)
	}
	if bytes.Equal(half(shifted, true), half(first, true)) {
		t.Error("card b's offset did not change its picture")
	}
}
