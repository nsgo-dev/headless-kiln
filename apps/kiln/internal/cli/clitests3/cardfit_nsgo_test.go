package clitests3

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// cardfitHazeTexture is cardfitTexture with a colour that changes with every pixel, so a card sampling the wrong texels shows, and a haze of alpha 4 (below the 0.02 threshold) wherever the shapes are clear: the overdraw a plain sprite draws and a card cuts.
func cardfitHazeTexture() *image.NRGBA {
	img := cardfitTexture()
	for y := range 32 {
		for x := range 64 {
			c := img.NRGBAAt(x, y)
			a := max(c.A, 4)
			img.SetNRGBA(x, y, color.NRGBA{uint8(40 + 3*x), uint8(250 - 7*y), uint8(90 + 5*(x%8)), a})
		}
	}
	return img
}

// TestCardfitNSGoRendersCards fits the two frames of a 64x32 sheet with -engine nsgo, builds the scene with NSGo Game and checks each polygon2d card's points and uv against the fit; it then renders the cards and the same frames as plain sprites of a TexturePacker atlas with NSGo Game's CPU canvas rasterizer at 64x32: inside each card the two match, and outside it the card draws nothing where the sprite draws its haze.
func TestCardfitNSGoRendersCards(t *testing.T) {
	dir := t.TempDir()
	sheet := filepath.Join(dir, "fx.png")
	if err := mediaexr.WritePNG(sheet, cardfitHazeTexture()); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	out := filepath.Join(outDir, "cut.json")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"cardfit", "-in", sheet, "-grid", "2x1", "-verts", "8", "-engine", "nsgo", "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliassetgraph.CardfitResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	scenePath := filepath.Join(outDir, "cut.scene.yaml")
	if len(doc.Engine) != 2 || doc.Engine[0] != scenePath || doc.Engine[1] != filepath.Join(outDir, "fx.png") {
		t.Fatalf("engine files %v", doc.Engine)
	}
	var cut mediasprite.CardfitSheet
	data, _ := os.ReadFile(out)
	if err := json.Unmarshal(data, &cut); err != nil || len(cut.Frames) != 2 {
		t.Fatalf("cutout %v: %+v", err, cut)
	}

	sc, ds, err := scene2d.Load2D(scenePath)
	if err != nil || sc.Built2D == nil {
		t.Fatalf("%v %v", err, ds)
	}
	var cards []*sceneformat.BuiltObject
	for _, l := range sc.Built2D.Layers {
		for _, o := range l.Objects {
			if o.Polygon != nil {
				cards = append(cards, o)
			}
		}
	}
	if len(cards) != 2 {
		t.Fatalf("%d polygon2d objects, want 2", len(cards))
	}
	for i, o := range cards {
		f := cut.Frames[i]
		p := o.Polygon
		if o.ID != f.Name || p.Texture.Empty() || len(p.Points) != f.Vertices || len(p.UV) != f.Vertices {
			t.Fatalf("card %s: %d points, %d uv, want %s with %d", o.ID, len(p.Points), len(p.UV), f.Name, f.Vertices)
		}
		for j, px := range f.Pixels {
			if math.Abs(float64(p.Points[j].X)-(px[0]-16)) > 1e-4 || math.Abs(float64(p.Points[j].Y)-(px[1]-16)) > 1e-4 {
				t.Errorf("card %s point %d = %v, want %v about the frame's centre", o.ID, j, p.Points[j], px)
			}
			if math.Abs(float64(p.UV[j].X)-(px[0]+float64(f.X))) > 1e-4 || math.Abs(float64(p.UV[j].Y)-px[1]) > 1e-4 {
				t.Errorf("card %s uv %d = %v, want %v on the sheet", o.ID, j, p.UV[j], px)
			}
		}
	}

	// The plain sprites: the same frames from a TexturePacker atlas of the sheet, pivoted at their centres where the cards are.
	atlas := `{"frames": {
  "fx_0": {"frame": {"x": 0, "y": 0, "w": 32, "h": 32}, "rotated": false, "trimmed": false, "spriteSourceSize": {"x": 0, "y": 0, "w": 32, "h": 32}, "sourceSize": {"w": 32, "h": 32}},
  "fx_1": {"frame": {"x": 32, "y": 0, "w": 32, "h": 32}, "rotated": false, "trimmed": false, "spriteSourceSize": {"x": 0, "y": 0, "w": 32, "h": 32}, "sourceSize": {"w": 32, "h": 32}}
}, "meta": {"image": "fx.png", "size": {"w": 64, "h": 32}, "scale": "1"}}`
	if err := os.WriteFile(filepath.Join(outDir, "fx.json"), []byte(atlas), 0o644); err != nil {
		t.Fatal(err)
	}
	var sprites []sceneformat.ObjectDoc
	for i, o := range cards {
		sprites = append(sprites, sceneformat.ObjectDoc{ID: o.ID, X: float32(16 + 32*i), Y: 16, OriginX: 16, OriginY: 16, Sprite: &sceneformat.SpriteRef{Atlas: "fx", Frame: o.ID}})
	}
	plain, err := sceneformat.Encode(&sceneformat.SceneDoc{Version: 3, Name: "plain", VirtualWidth: 64, VirtualHeight: 32, Layers: []sceneformat.LayerDoc{{Name: "sprites", Space: sceneformat.SpaceWorld, Objects: sprites}}})
	if err != nil {
		t.Fatal(err)
	}
	plainPath := filepath.Join(outDir, "plain.scene.yaml")
	if err := os.WriteFile(plainPath, plain, 0o644); err != nil {
		t.Fatal(err)
	}
	ps, ds, err := scene2d.Load2D(plainPath)
	if err != nil || ps.Built2D == nil {
		t.Fatalf("%v %v", err, ds)
	}

	opts := rendercore.Options2D{W: 64, H: 32, SS: 1, Transparent: true}
	cardImg, _ := rendercore.Frame2D(sc.Built2D, opts)
	spriteImg, _ := rendercore.Frame2D(ps.Built2D, opts)
	inside, haze := 0, 0
	for y := range 32 {
		for x := range 64 {
			f := cut.Frames[x/32]
			pt := [2]float64{float64(x%32) + 0.5, float64(y) + 0.5}
			c, s := cardImg.RGBAAt(x, y), spriteImg.RGBAAt(x, y)
			switch {
			case mediasprite.CardfitContains(f.Pixels, pt, -1):
				inside++
				if d := max(absDiff(c.R, s.R), absDiff(c.G, s.G), absDiff(c.B, s.B), absDiff(c.A, s.A)); d > 2 {
					t.Errorf("pixel %d,%d inside card %s: card %v, sprite %v", x, y, f.Name, c, s)
				}
			case !mediasprite.CardfitContains(f.Pixels, pt, 1):
				if c.A != 0 {
					t.Errorf("pixel %d,%d outside card %s drawn: %v", x, y, f.Name, c)
				}
				if s.A > 0 {
					haze++
				}
			}
		}
	}
	if inside < 400 || haze < 400 {
		t.Fatalf("%d pixels inside the cards, %d of the sprites' haze outside them; want both at least 400", inside, haze)
	}
}

func absDiff(a, b uint8) int {
	return int(math.Abs(float64(a) - float64(b)))
}
