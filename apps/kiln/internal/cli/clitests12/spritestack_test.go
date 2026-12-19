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
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/game2d/spritestack"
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
