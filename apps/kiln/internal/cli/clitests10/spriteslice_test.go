package clitests10

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// TestSpritesliceAtlas slices a keyed sheet into clips by row with a shared baseline, and reads the atlas back with NSGo Game's sprite.LoadAtlas, which finds each clip and puts every frame's pivot on its feet on the row's ground, and with the atlas reader texspritelight -atlas uses, in both formats; a second run writes the same bytes.
func TestSpritesliceAtlas(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "gen.png")
	rects := clitest4.SpritesliceSheet(t, in)
	atlasPath := filepath.Join(dir, "out", "hero.json")
	code, stdout, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", atlasPath, "-clips", "idle,walk", "-loop=walk", "-pivot", "baseline", "-overlay", filepath.Join(dir, "out", "overlay.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.SpritesliceResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	sheetPath := filepath.Join(dir, "out", "hero.png")
	if doc.Key != "#ff00ff" || doc.Sheet != sheetPath || doc.Image != sheetPath || len(doc.Frames) != 5 || doc.Rows != 2 || !reflect.DeepEqual(doc.Clips, []string{"idle", "walk"}) {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(atlasPath)
	if err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "overlay.png")); err != nil {
		t.Fatal(err)
	}

	at := clitest3.LoadAtlas(t, png, data)
	anchors := [][2]float32{{12, 30}, {38, 30}, {13, 66}, {39, 66}, {68, 66}}
	clips := []struct {
		name  string
		first int
		n     int
		loop  bool
	}{{"idle", 0, 2, false}, {"walk", 2, 3, true}}
	for _, c := range clips {
		an, ok := at.Animations[c.name]
		if !ok || len(an.Frames) != c.n || an.Loop != c.loop {
			t.Fatalf("animation %s: %+v", c.name, an)
		}
		for i, af := range an.Frames {
			f := af.Frame
			r := rects[c.first+i]
			if f.X != float32(r.Min.X) || f.Y != float32(r.Min.Y) || f.W != float32(r.Dx()) || f.H != float32(r.Dy()) {
				t.Errorf("%s frame %d at %v %v %v %v, want %v", c.name, i, f.X, f.Y, f.W, f.H, r)
			}
			// The pivot, in the untrimmed picture, back on the sheet.
			ax, ay := f.X-f.OffsetX+f.PivotX, f.Y-f.OffsetY+f.PivotY
			want := anchors[c.first+i]
			if d := max(abs32(ax-want[0]), abs32(ay-want[1])); d > 0.01 {
				t.Errorf("%s frame %d anchors at (%v, %v), want %v", c.name, i, ax, ay, want)
			}
		}
	}
	got, err := mediasprite.SpriteFrameRects(data, 120, 70)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, rects) {
		t.Fatalf("SpriteFrameRects %v, want %v", got, rects)
	}

	kiln := filepath.Join(dir, "kiln.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", kiln, "-sheet", filepath.Join(dir, "kiln.png"), "-rows-as-clips", "-atlas-format", "kiln"); code != clicore.ExitOK {
		t.Fatalf("kiln format: exit %d: %s %s", code, stdout, stderr)
	}
	kdata, err := os.ReadFile(kiln)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := mediasprite.SpriteFrameRects(kdata, 120, 70); err != nil || !reflect.DeepEqual(got, rects) {
		t.Fatalf("kiln format rects %v (%v), want %v", got, err, rects)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "texspritelight", "-in", sheetPath, "-atlas", atlasPath, "-out-dir", filepath.Join(dir, "lit")); code != clicore.ExitOK {
		t.Fatalf("texspritelight -atlas: exit %d: %s %s", code, stdout, stderr)
	}

	again := filepath.Join(dir, "again", "hero.json")
	if code, _, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", again, "-clips", "idle,walk", "-loop=walk", "-pivot", "baseline"); code != clicore.ExitOK {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	data2, _ := os.ReadFile(again)
	png2, _ := os.ReadFile(filepath.Join(dir, "again", "hero.png"))
	if !bytes.Equal(data, data2) || !bytes.Equal(png, png2) {
		t.Fatal("a second run wrote different bytes")
	}
}

// TestSpritesliceAlphaSheet slices a sheet that already has alpha in place: the atlas names the input, relative to the atlas, and no cleaned sheet is written unless asked for.
func TestSpritesliceAlphaSheet(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for _, r := range []image.Rectangle{image.Rect(2, 2, 12, 18), image.Rect(20, 4, 30, 18)} {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetNRGBA(x, y, color.NRGBA{200, 100, 50, 255})
			}
		}
	}
	in := filepath.Join(dir, "art", "props.png")
	if err := os.MkdirAll(filepath.Dir(in), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest3.WriteTestNRGBA(t, in, img)
	out := filepath.Join(dir, "atlas", "props.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", out); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Frames map[string]json.RawMessage `json:"frames"`
		Meta   struct {
			Image     string `json:"image"`
			FrameTags []any  `json:"frameTags"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Meta.Image != "../art/props.png" || len(doc.Frames) != 2 || doc.Frames["props_0001"] == nil || len(doc.Meta.FrameTags) != 0 {
		t.Fatalf("atlas %s", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "atlas", "props.png")); err == nil {
		t.Fatal("wrote a sheet for an alpha input")
	}
}

func TestSpritesliceErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "gen.png")
	clitest4.SpritesliceSheet(t, in)
	out := filepath.Join(dir, "a.json")
	for _, args := range [][]string{
		{"-o", out},
		{"-in", in},
		{"-in", in, "-o", out, "-pivot", "top"},
		{"-in", in, "-o", out, "-key", "teal"},
		{"-in", in, "-o", out, "-min-area", "0"},
		{"-in", in, "-o", out, "-atlas-format", "unity"},
		{"-in", in, "-o", out, "-loop"},
		{"-in", in, "-o", out, "-clips", "idle,walk", "-loop=run"},
		{"-in", in, "-o", out, "-clips", "idle walk"},
		{"-in", in, "-o", out, "-sheet", in},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"spriteslice"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", out, "-clips", "a,b,c"); code != clicore.ExitFailed {
		t.Errorf("-clips with a name per row too many: exit %d, %s", code, stderr)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
