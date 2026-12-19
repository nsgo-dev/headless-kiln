package clitests12

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritestack"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// stackCAD is a CAD file of the given parts in metres, with a red and a blue material.
func stackCAD(t *testing.T, dir, name, parts string) string {
	t.Helper()
	return clitest1.WriteTestFile(t, filepath.Join(dir, name+".cad.yaml"), "version: 1\nname: "+name+"\nunits: m\nmaterials:\n  red:\n    color: '#ff0000'\n  blue:\n    color: '#0000ff'\nparts:\n"+parts)
}

const (
	stackCube     = "  - {name: body, material: red, primitive: box, size: [1, 1, 1]}\n"
	stackTwoColor = "  - {name: low, material: red, primitive: box, size: [1, 0.5, 1], move: [0, -0.25, 0]}\n  - {name: high, material: blue, primitive: box, size: [1, 0.5, 1], move: [0, 0.25, 0]}\n"
	stackCone     = "  - {name: body, material: red, primitive: cone, radiusBottom: 0.5, radiusTop: 0, height: 1, segments: 64}\n"
)

// runStack runs kiln spritestack and decodes its result, the layers cut from its sheet and its sidecar.
func runStack(t *testing.T, args ...string) (clidraw.SpritestackResult, []*image.RGBA, spritestack.Sidecar) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"spritestack"}, append(args, "-json")...)...)
	if code != clicore.ExitOK {
		t.Fatalf("spritestack %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc clidraw.SpritestackResult
	clitest1.DecodeOne(t, stdout, &doc)
	var sc spritestack.Sidecar
	data, err := os.ReadFile(doc.Sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &sc); err != nil {
		t.Fatal(err)
	}
	sheet := clitest1.ReadPNG(t, doc.File)
	if sheet.Bounds().Dx() != sc.Columns*sc.LayerSize[0] || sheet.Bounds().Dy() != sc.Rows*sc.LayerSize[1] || sc.Layers != doc.Layers || len(sc.Frames) != sc.Layers || sc.Order != spritestack.OrderBottomToTop {
		t.Fatalf("sheet %v, sidecar %+v, result %+v", sheet.Bounds(), sc, doc)
	}
	var layers []*image.RGBA
	for i, f := range sc.Frames {
		if f.Layer != i || f.W != sc.LayerSize[0] || f.H != sc.LayerSize[1] || f.X != (i%sc.Columns)*f.W || f.Y != (i/sc.Columns)*f.H || f.Offset != [2]float64{0, -sc.Step * float64(i)} {
			t.Fatalf("frame %d %+v of sidecar %+v", i, f, sc)
		}
		layers = append(layers, sheet.SubImage(image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)).(*image.RGBA))
	}
	return doc, layers, sc
}

// layerColors counts each colour of the opaque pixels of l, which must be fully opaque or fully transparent.
func layerColors(t *testing.T, l *image.RGBA) map[color.RGBA]int {
	t.Helper()
	out := map[color.RGBA]int{}
	b := l.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := l.RGBAAt(x, y)
			switch c.A {
			case 0:
			case 255:
				out[c]++
			default:
				t.Fatalf("pixel (%d, %d) has alpha %d", x, y, c.A)
			}
		}
	}
	return out
}

var (
	stackRed  = color.RGBA{R: 255, A: 255}
	stackBlue = color.RGBA{B: 255, A: 255}
)

// TestSpritestackCube slices a red unit cube at 16 pixels a metre into 16 full red 16x16 layers, writes the Godot script and scene the sidecar describes, and writes the same bytes again.
func TestSpritestackCube(t *testing.T) {
	dir := t.TempDir()
	src := stackCAD(t, dir, "cube", stackCube)
	out := filepath.Join(dir, "out", "cube-stack.png")
	doc, layers, sc := runStack(t, src, "-size", "16", "-o", out)
	if doc.Source != "mesh" || doc.Layers != 16 || doc.LayerWidth != 16 || doc.LayerHeight != 16 || doc.Voxels != 16*16*16 || doc.PixelsPerMetre != 16 || sc.Columns != 16 || sc.Rows != 1 || sc.Pivot != [2]float64{8, 8} || sc.Step != 1 {
		t.Fatalf("result %+v, sidecar %+v", doc, sc)
	}
	for i, l := range layers {
		if c := layerColors(t, l); len(c) != 1 || c[stackRed] != 256 {
			t.Fatalf("layer %d colours %v, want 256 red", i, c)
		}
	}
	gd, err := os.ReadFile(doc.GodotScript)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"extends Node2D", "@export var layers := 16", "@export var columns := 16", "@export var layer_size := Vector2i(16, 16)", "@export var pivot := Vector2(8.0, 8.0)", "@export var step := 1.0", "draw_set_transform(Vector2(0, -i * step), angle)"} {
		if !strings.Contains(string(gd), want) {
			t.Errorf("Godot script lacks %q:\n%s", want, gd)
		}
	}
	tscn, err := os.ReadFile(doc.GodotScene)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`path="res://cube-stack.gd"`, `path="res://cube-stack.png"`, `[node name="cube" type="Node2D"]`, "texture_filter = 1"} {
		if !strings.Contains(string(tscn), want) {
			t.Errorf("Godot scene lacks %q:\n%s", want, tscn)
		}
	}
	if len(sc.Manual.GameMaker) == 0 || !strings.Contains(strings.Join(sc.Manual.GameMaker, "\n"), "draw_sprite_ext(sprite_index, i, x, y - i * 1,") || len(sc.Manual.Godot) == 0 {
		t.Errorf("manual %+v", sc.Manual)
	}

	first := map[string][]byte{}
	for _, p := range []string{doc.File, doc.Sidecar, doc.GodotScript, doc.GodotScene} {
		first[p], _ = os.ReadFile(p)
	}
	runStack(t, src, "-size", "16", "-o", out)
	for p, b := range first {
		if again, _ := os.ReadFile(p); !bytes.Equal(again, b) {
			t.Errorf("%s changed on a second run", p)
		}
	}
}

// TestSpritestackCone slices a cone into discs that shrink layer by layer, each inside the cone's radius at its bottom and covering most of the disc at its top.
func TestSpritestackCone(t *testing.T) {
	dir := t.TempDir()
	_, layers, sc := runStack(t, stackCAD(t, dir, "cone", stackCone), "-size", "32", "-o", filepath.Join(dir, "cone.png"))
	if len(layers) != 32 || sc.LayerSize != [2]int{32, 32} {
		t.Fatalf("%d layers of %v", len(layers), sc.LayerSize)
	}
	prev := math.MaxInt
	for j, l := range layers {
		// The cone's radius in pixels at the layer's bottom and top.
		rBot, rTop := 16*(1-float64(j)/32), 16*(1-float64(j+1)/32)
		n := 0
		b := l.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if l.RGBAAt(x, y).A == 0 {
					continue
				}
				n++
				if r := math.Hypot(float64(x-b.Min.X)+0.5-16, float64(y-b.Min.Y)+0.5-16); r > rBot+1 {
					t.Errorf("layer %d pixel (%d, %d) is %.2f px from the axis, beyond the cone's %.2f", j, x-b.Min.X, y-b.Min.Y, r, rBot)
				}
			}
		}
		if n > prev {
			t.Errorf("layer %d has %d pixels, more than the %d below it", j, n, prev)
		}
		if want := math.Pi * (rTop - 1) * (rTop - 1); rTop > 1 && float64(n) < want {
			t.Errorf("layer %d has %d pixels, fewer than %.0f of its top's disc", j, n, want)
		}
		prev = n
	}
	if prev >= 16 {
		t.Errorf("top layer has %d pixels, want a point", prev)
	}
}

// TestSpritestackTwoColors slices a red box under a blue one: the lower half of the layers is wholly red and the upper wholly blue, and the preview draws them turned as a game would, held to a golden.
func TestSpritestackTwoColors(t *testing.T) {
	dir := t.TempDir()
	src := stackCAD(t, dir, "twotone", stackTwoColor)
	_, layers, _ := runStack(t, src, "-size", "16", "-o", filepath.Join(dir, "twotone.png"))
	if len(layers) != 16 {
		t.Fatalf("%d layers, want 16", len(layers))
	}
	for j, l := range layers {
		want := stackRed
		if j >= 8 {
			want = stackBlue
		}
		if c := layerColors(t, l); len(c) != 1 || c[want] != 256 {
			t.Errorf("layer %d colours %v, want 256 of %v", j, c, want)
		}
	}

	doc, _, _ := runStack(t, src, "-size", "8", "-o", filepath.Join(dir, "small.png"), "-preview", "-preview-angles", "0,30,45", "-preview-scale", "1")
	got := clitest1.ReadPNG(t, doc.Preview)
	if got.Bounds().Dx() > 64 || got.Bounds().Dy() > 36 {
		t.Fatalf("preview is %v, beyond a 64x36 golden", got.Bounds())
	}
	golden := filepath.Join("testdata", "golden", "spritestack-preview.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
}

// stackVox is a .vox file of a 3x2x4 model whose voxel (x, y, z) is filled when x+y+z is even, in palette index z+1.
func stackVox(palette [4][3]uint8) []byte {
	i32 := func(b []byte, v int) []byte { return binary.LittleEndian.AppendUint32(b, uint32(v)) }
	var chunks []byte
	chunk := func(id string, content []byte) {
		chunks = append(i32(i32(append(chunks, id...), len(content)), 0), content...)
	}
	chunk("SIZE", i32(i32(i32(nil, 3), 2), 4))
	var xyzi []byte
	n := 0
	for z := range 4 {
		for y := range 2 {
			for x := range 3 {
				if (x+y+z)%2 == 0 {
					xyzi = append(xyzi, uint8(x), uint8(y), uint8(z), uint8(z+1))
					n++
				}
			}
		}
	}
	chunk("XYZI", append(i32(nil, n), xyzi...))
	rgba := make([]byte, 1024)
	for i, c := range palette {
		copy(rgba[i*4:], []byte{c[0], c[1], c[2], 255})
	}
	chunk("RGBA", rgba)
	b := append([]byte("VOX "), 150, 0, 0, 0)
	return append(i32(i32(append(b, "MAIN"...), 0), len(chunks)), chunks...)
}

// TestSpritestackVox maps each voxel layer of a .vox file to one layer, voxel for pixel in its exact palette colour, laid out three to a row, and refuses the mesh resolution flags.
func TestSpritestackVox(t *testing.T) {
	dir := t.TempDir()
	palette := [4][3]uint8{{201, 13, 77}, {12, 250, 3}, {91, 92, 93}, {1, 2, 254}}
	in := filepath.Join(dir, "checker.vox")
	if err := os.WriteFile(in, stackVox(palette), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, layers, sc := runStack(t, in, "-columns", "3", "-step", "2", "-o", filepath.Join(dir, "checker.png"))
	if doc.Source != "vox" || len(layers) != 4 || sc.LayerSize != [2]int{3, 2} || sc.Columns != 3 || sc.Rows != 2 || sc.Step != 2 || doc.Voxels != 12 {
		t.Fatalf("result %+v, sidecar %+v", doc, sc)
	}
	for z, l := range layers {
		want := color.RGBA{R: palette[z][0], G: palette[z][1], B: palette[z][2], A: 255}
		for y := range 2 {
			for x := range 3 {
				// MagicaVoxel's +Y is glTF's -Z, the top of the layer image.
				got := l.RGBAAt(l.Bounds().Min.X+x, l.Bounds().Min.Y+1-y)
				if (x+y+z)%2 == 0 && got != want || (x+y+z)%2 != 0 && got.A != 0 {
					t.Errorf("layer %d voxel (%d, %d) = %v, want %v filled %v", z, x, y, got, want, (x+y+z)%2 == 0)
				}
			}
		}
	}
	for _, args := range [][]string{{in, "-size", "8"}, {in, "-layers", "2"}, {filepath.Join(dir, "x.cad.yaml"), "-size", "8", "-ppm", "10"}, {in, "-o", filepath.Join(dir, "x.jpg")}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"spritestack"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("spritestack %v: exit %d, want usage error\n%s", args, code, stderr)
		}
	}
}

// stackStage is a scene of a model on a ground plane with a sea beyond it, as the pelican example stages its bird: a unit body box with a half-metre head box above it.
const stackStage = `version: 4
name: Stage
layers:
  - name: main
    objects:
      - {id: cam, "y": 6, rotX: -1.5708, camera: {fov: 50, current: true}}
      - {id: ground, scaleX: 40, scaleZ: 40, mesh: plane}
      - {id: sea, "y": 0.004, posZ: -26, scaleX: 80, scaleZ: 40, mesh: plane}
      - id: bird
        "y": 0.5
        children:
          - {id: body, mesh: box}
          - {id: head, "y": 0.75, mesh: box, scaleX: 0.5, scaleY: 0.5, scaleZ: 0.5}
`

// layerPixels counts the opaque pixels of each layer.
func layerPixels(t *testing.T, layers []*image.RGBA) []int {
	t.Helper()
	var out []int
	for _, l := range layers {
		n := 0
		for _, c := range layerColors(t, l) {
			n += c
		}
		out = append(out, n)
	}
	return out
}

// TestSpritestackSceneSubject slices a model standing on a ground plane: by default the flat ground and sea are left out, so the model fills its layers; -isolate, -target and -hide choose objects as kiln sprite does, and the pelican example slices into many layers.
func TestSpritestackSceneSubject(t *testing.T) {
	dir := t.TempDir()
	src := clitest1.WriteTestFile(t, filepath.Join(dir, "stage.scene.yaml"), stackStage)
	want := func(body, head int) []int {
		var px []int
		for range body {
			px = append(px, 256)
		}
		for range head {
			px = append(px, 64)
		}
		return px
	}
	for _, c := range []struct {
		name    string
		args    []string
		px      []int
		skipped []string
	}{
		{"default", []string{"-size", "16"}, want(16, 8), []string{"ground", "sea"}},
		{"isolate", []string{"-size", "16", "-isolate", "bird"}, want(16, 8), nil},
		{"hide", []string{"-size", "16", "-hide", "head"}, want(16, 0), []string{"ground", "sea"}},
	} {
		doc, layers, _ := runStack(t, append([]string{src, "-o", filepath.Join(dir, c.name+".png")}, c.args...)...)
		if got := layerPixels(t, layers); doc.LayerWidth != 16 || doc.LayerHeight != 16 || !slices.Equal(got, c.px) || !slices.Equal(doc.Skipped, c.skipped) {
			t.Errorf("%s: %dx%d layers of pixels %v, skipped %v; want 16x16 of %v, skipped %v", c.name, doc.LayerWidth, doc.LayerHeight, got, doc.Skipped, c.px, c.skipped)
		}
	}
	doc, layers, _ := runStack(t, src, "-ppm", "16", "-target", "head", "-o", filepath.Join(dir, "head.png"))
	if got := layerPixels(t, layers); doc.LayerWidth != 8 || !slices.Equal(got, []int{64, 64, 64, 64, 64, 64, 64, 64}) || doc.Skipped != nil {
		t.Errorf("-target head: %d wide layers of pixels %v, skipped %v", doc.LayerWidth, got, doc.Skipped)
	}
	// The stage alone is all -isolate leaves, so it is sliced: one layer, the 40 m ground at 16 pixels.
	doc, _, _ = runStack(t, src, "-size", "16", "-isolate", "ground", "-o", filepath.Join(dir, "ground.png"))
	if doc.Layers != 1 {
		t.Errorf("-isolate ground: %d layers, want 1", doc.Layers)
	}
	for _, args := range [][]string{{src, "-target", "nope"}, {src, "-isolate", "nope"}, {src, "-vox-scale", "2"}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"spritestack"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("spritestack %v: exit %d, want usage error\n%s", args, code, stderr)
		}
	}

	pelican := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	doc, layers, _ = runStack(t, pelican, "-size", "32", "-o", filepath.Join(dir, "pelican.png"))
	if doc.Layers < 24 || !slices.Contains(doc.Skipped, "ground") || !slices.Contains(doc.Skipped, "sea") {
		t.Fatalf("pelican: %d layers, skipped %v; want the bird and bike in many layers without the ground and sea", doc.Layers, doc.Skipped)
	}
	empty := 0
	for _, n := range layerPixels(t, layers) {
		if n == 0 {
			empty++
		}
	}
	if empty > doc.Layers/4 {
		t.Errorf("pelican: %d of %d layers are empty", empty, doc.Layers)
	}
}

// TestSpritestackPartsMeet slices a red box overlapping a blue one, the red box's faces running through the blue a fraction of a pixel from blue pixels on its skin: every pixel whose centre lies inside only one box takes that box's colour, so neither colour speckles the other where they meet.
func TestSpritestackPartsMeet(t *testing.T) {
	dir := t.TempDir()
	src := stackCAD(t, dir, "meet", "  - {name: a, material: red, primitive: box, size: [1.06, 1, 1]}\n  - {name: b, material: blue, primitive: box, size: [1, 1, 1], move: [0.5, 0.3, 0.3]}\n")
	doc, layers, _ := runStack(t, src, "-ppm", "20", "-o", filepath.Join(dir, "meet.png"))
	if doc.LayerWidth != 31 || doc.LayerHeight != 26 || len(layers) != 26 {
		t.Fatalf("%d layers of %dx%d, want 26 of 31x26", len(layers), doc.LayerWidth, doc.LayerHeight)
	}
	in := func(p, lo, hi [3]float64) bool {
		return p[0] > lo[0] && p[0] < hi[0] && p[1] > lo[1] && p[1] < hi[1] && p[2] > lo[2] && p[2] < hi[2]
	}
	bad := 0
	for j, l := range layers {
		b := l.Bounds()
		for k := range 26 {
			for i := range 31 {
				// The 31 pixels' 1.55 m centre on the boxes' 1.53 m.
				p := [3]float64{-0.54 + (float64(i)+0.5)*0.05, -0.5 + (float64(j)+0.5)*0.05, -0.5 + (float64(k)+0.5)*0.05}
				inA, inB := in(p, [3]float64{-0.53, -0.5, -0.5}, [3]float64{0.53, 0.5, 0.5}), in(p, [3]float64{0, -0.2, -0.2}, [3]float64{1, 0.8, 0.8})
				got := l.RGBAAt(b.Min.X+i, b.Min.Y+k)
				var want color.RGBA
				switch {
				case inA && !inB:
					want = stackRed
				case inB && !inA:
					want = stackBlue
				default:
					if got.A != 0 && got != stackRed && got != stackBlue {
						t.Errorf("layer %d pixel (%d, %d) = %v, neither box's colour", j, i, k, got)
					}
					continue
				}
				if got != want {
					if bad++; bad <= 10 {
						t.Errorf("layer %d pixel (%d, %d) at %v = %v, want %v", j, i, k, p, got, want)
					}
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels inside one box take another colour", bad)
	}
}

// TestSpritestackVoxScale scales a .vox file by 2, doubling its layers and pixels in their exact palette colours, and by 1/2, keeping each block's middle voxel, and refuses scales that are not whole or one over whole.
func TestSpritestackVoxScale(t *testing.T) {
	dir := t.TempDir()
	palette := [4][3]uint8{{201, 13, 77}, {12, 250, 3}, {91, 92, 93}, {1, 2, 254}}
	in := filepath.Join(dir, "checker.vox")
	if err := os.WriteFile(in, stackVox(palette), 0o644); err != nil {
		t.Fatal(err)
	}
	// voxel is the checker's pixel at (x, y) of layer z, y counted from the image's top.
	voxel := func(x, y, z int) color.RGBA {
		if (x+(1-y)+z)%2 != 0 {
			return color.RGBA{}
		}
		return color.RGBA{R: palette[z][0], G: palette[z][1], B: palette[z][2], A: 255}
	}
	for _, c := range []struct {
		scale   string
		w, h, n int
		ppm     float64
		src     func(o int) int
	}{
		{"2", 6, 4, 8, 20, func(o int) int { return o / 2 }},
		{"1/2", 2, 1, 2, 5, func(o int) int { return 2*o + 1 }},
		{"0.5", 2, 1, 2, 5, func(o int) int { return 2*o + 1 }},
	} {
		doc, layers, sc := runStack(t, in, "-vox-scale", c.scale, "-o", filepath.Join(dir, "x"+strings.ReplaceAll(c.scale, "/", "-")+".png"))
		if len(layers) != c.n || sc.LayerSize != [2]int{c.w, c.h} || math.Abs(doc.PixelsPerMetre-c.ppm) > 1e-9 {
			t.Fatalf("-vox-scale %s: %d layers of %v at %v px/m, want %d of %dx%d at %v", c.scale, len(layers), sc.LayerSize, doc.PixelsPerMetre, c.n, c.w, c.h, c.ppm)
		}
		voxels := 0
		for z, l := range layers {
			b := l.Bounds()
			for y := range c.h {
				for x := range c.w {
					want := voxel(min(2, c.src(x)), min(1, c.src(y)), min(3, c.src(z)))
					if got := l.RGBAAt(b.Min.X+x, b.Min.Y+y); got != want {
						t.Errorf("-vox-scale %s: layer %d pixel (%d, %d) = %v, want %v", c.scale, z, x, y, got, want)
					}
					if want.A != 0 {
						voxels++
					}
				}
			}
		}
		if doc.Voxels != voxels {
			t.Errorf("-vox-scale %s: %d voxels, counted %d", c.scale, doc.Voxels, voxels)
		}
	}
	for _, s := range []string{"0", "-2", "1.5", "3/2", "0.3", "x"} {
		if code, _, stderr := clitest1.RunCapture(t, "spritestack", in, "-vox-scale", s, "-o", filepath.Join(dir, "bad.png")); code != clicore.ExitUsage {
			t.Errorf("-vox-scale %s: exit %d, want usage error\n%s", s, code, stderr)
		}
	}
}
