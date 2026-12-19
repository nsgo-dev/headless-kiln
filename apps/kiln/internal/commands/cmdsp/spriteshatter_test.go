package cmdsp

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeCrate writes a 40x30 crate with a round hole and returns its path.
func writeCrate(t *testing.T, dir string) (string, *image.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for y := 2; y < 28; y++ {
		for x := 3; x < 37; x++ {
			if math.Hypot(float64(x)-24.5, float64(y)-12.5) < 4 {
				continue
			}
			c := color.NRGBA{160, 110, 60, 255}
			if x < 5 || x > 34 || y < 4 || y > 25 || x == y+5 {
				c = color.NRGBA{90, 60, 30, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	path := filepath.Join(dir, "crate.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path, img
}

func decodePNG(t *testing.T, path string) *image.NRGBA {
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
	out := image.NewNRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func runShatter(t *testing.T, args ...string) spriteshatterResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"spriteshatter"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("spriteshatter %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc spriteshatterResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func TestSpriteshatterEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in, src := writeCrate(t, dir)
	outDir := filepath.Join(dir, "out")
	prev := filepath.Join(dir, "preview.png")
	doc := runShatter(t, in, "-pieces", "10", "-seed", "4", "-impact", "12,10", "-o", outDir, "-preview", prev)
	sheet := doc.Sheet
	if sheet.Seeding != "impact" || len(sheet.Shards) == 0 || len(sheet.Shards) > 10 {
		t.Fatalf("seeding %q, %d shards", sheet.Seeding, len(sheet.Shards))
	}
	if sheet.Impact == nil || *sheet.Impact != [2]float64{12, 10} || sheet.SourceW != 40 || sheet.SourceH != 30 {
		t.Fatalf("sheet header %+v", sheet)
	}
	data, err := os.ReadFile(filepath.Join(outDir, "shatter.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk SpriteshatterSheet
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(onDisk, sheet) {
		t.Fatal("shatter.json differs from the -json sheet")
	}
	atlas := decodePNG(t, filepath.Join(outDir, "atlas.png"))
	if atlas.Rect.Dx() != sheet.Width || atlas.Rect.Dy() != sheet.Height {
		t.Fatalf("atlas is %v, sheet says %dx%d", atlas.Rect, sheet.Width, sheet.Height)
	}
	// Every shard's own PNG and its atlas frame hold the same pixels, and drawn at their offsets they rebuild the crate.
	rebuilt := image.NewNRGBA(src.Rect)
	for _, s := range sheet.Shards {
		own := decodePNG(t, filepath.Join(outDir, filepath.FromSlash(s.Image)))
		if own.Rect.Dx() != s.W || own.Rect.Dy() != s.H || s.Frame.W != s.W || s.Frame.H != s.H {
			t.Fatalf("%s: png %v, frame %+v, want %dx%d", s.Name, own.Rect, s.Frame, s.W, s.H)
		}
		if len(s.Pieces) == 0 || s.Mass <= 0 || s.Area <= 0 {
			t.Fatalf("%s: %d pieces, mass %v, area %d", s.Name, len(s.Pieces), s.Mass, s.Area)
		}
		for y := range s.H {
			for x := range s.W {
				p := own.NRGBAAt(x, y)
				if p != atlas.NRGBAAt(s.Frame.X+x, s.Frame.Y+y) {
					t.Fatalf("%s: atlas pixel %d,%d differs from its PNG", s.Name, x, y)
				}
				if p.A > 0 {
					if rebuilt.NRGBAAt(s.X+x, s.Y+y).A > 0 {
						t.Fatalf("%s: pixel %d,%d is in two shards", s.Name, s.X+x, s.Y+y)
					}
					rebuilt.SetNRGBA(s.X+x, s.Y+y, p)
				}
			}
		}
	}
	if !bytes.Equal(rebuilt.Pix, src.Pix) {
		t.Fatal("the shards do not rebuild the crate")
	}
	if p := decodePNG(t, prev); p.Rect.Dx() <= 40 || p.Rect.Dy() <= 30 {
		t.Fatalf("preview is %v, not larger than the sprite", p.Rect)
	}

	again := runShatter(t, in, "-pieces", "10", "-seed", "4", "-impact", "12,10", "-o", filepath.Join(dir, "again"))
	if !reflect.DeepEqual(again.Sheet, sheet) {
		t.Fatal("the same seed gave different shards")
	}
	radial := runShatter(t, in, "-pieces", "16", "-radial", "-o", filepath.Join(dir, "radial"))
	if radial.Sheet.Seeding != "radial" || radial.Sheet.Origin != [2]float64{20, 15} {
		t.Fatalf("radial seeding %q from %v", radial.Sheet.Seeding, radial.Sheet.Origin)
	}
	if def := runShatter(t, in); def.Output != strings.TrimSuffix(in, ".png")+"-shatter" {
		t.Fatalf("default output %q", def.Output)
	}
}

func TestSpriteshatterUsage(t *testing.T) {
	dir := t.TempDir()
	in, _ := writeCrate(t, dir)
	for _, args := range [][]string{
		{},
		{in, in},
		{in, "-pieces", "0"},
		{in, "-impact", "nope"},
		{in, "-impact-bias", "0.5"},
		{in, "-preview", filepath.Join(dir, "p.jpg")},
		{filepath.Join(dir, "missing.png")},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"spriteshatter"}, args...), bytes.NewReader(nil), &out, &errBuf); code == ExitOK {
			t.Fatalf("spriteshatter %v succeeded", args)
		}
	}
}
