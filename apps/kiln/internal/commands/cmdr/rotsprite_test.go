package cmdr

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeArrow writes a 9x5 arrow pointing right, with an outline and a half-transparent tail, and returns its path.
func writeArrow(t *testing.T, dir string) (string, *image.NRGBA) {
	t.Helper()
	pal := map[byte]color.NRGBA{
		'o': {R: 20, G: 20, B: 30, A: 255},
		'r': {R: 220, G: 60, B: 40, A: 255},
		't': {R: 220, G: 60, B: 40, A: 120},
	}
	rows := []string{
		".....o...",
		"tooooro..",
		"trrrrrrro",
		"tooooro..",
		".....o...",
	}
	img := image.NewNRGBA(image.Rect(0, 0, 9, 5))
	for y, r := range rows {
		for x := range r {
			img.SetNRGBA(x, y, pal[r[x]])
		}
	}
	path := filepath.Join(dir, "arrow.png")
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

func runRotsprite(t *testing.T, args ...string) rotspriteResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"rotsprite"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("rotsprite %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc rotspriteResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func readPNG(t *testing.T, path string) *image.NRGBA {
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
	n, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("%s decodes as %T", path, img)
	}
	return n
}

func TestRotspriteEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in, src := writeArrow(t, dir)

	// One angle: the default output beside the input, on a canvas grown to fit.
	doc := runRotsprite(t, in, "-angle", "30")
	if want := filepath.Join(dir, "arrow-rotsprite.png"); doc.Output != want || doc.Meta != "" {
		t.Fatalf("output %q meta %q", doc.Output, doc.Meta)
	}
	one := readPNG(t, doc.Output)
	if one.Rect.Dx() != doc.Sheet.Width || one.Rect.Dy() != doc.Sheet.Height || len(doc.Sheet.Frames) != 1 || doc.Sheet.Width <= 9 || doc.Sheet.Height <= 5 {
		t.Fatalf("%dx%d image, report %+v", one.Rect.Dx(), one.Rect.Dy(), doc.Sheet)
	}
	if doc.Sheet.Pivot.X != 4.5-float64(doc.Sheet.Origin.X) || doc.Sheet.Pivot.Y != 2.5-float64(doc.Sheet.Origin.Y) {
		t.Errorf("pivot %v origin %v", doc.Sheet.Pivot, doc.Sheet.Origin)
	}
	again := runRotsprite(t, in, "-angle", "30", "-o", filepath.Join(dir, "again.png"))
	if a, b := read(t, doc.Output), read(t, again.Output); !bytes.Equal(a, b) {
		t.Error("two runs wrote different bytes")
	}

	// A quarter turn is the sprite's pixels moved, and -crop keeps the source's size.
	q := readPNG(t, runRotsprite(t, in, "-angle", "-90", "-o", filepath.Join(dir, "q.png")).Output)
	if q.Rect.Dx() != 5 || q.Rect.Dy() != 9 {
		t.Fatalf("-90 degrees is %v", q.Rect)
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 9; x++ {
			if got, want := q.NRGBAAt(4-y, x), src.NRGBAAt(x, y); got != want && want.A != 0 {
				t.Fatalf("-90 degrees: pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
	c := runRotsprite(t, in, "-angle", "45", "-crop", "-o", filepath.Join(dir, "c.png"))
	if c.Sheet.Width != 9 || c.Sheet.Height != 5 || c.Sheet.Origin != (RotspritePoint{}) {
		t.Errorf("-crop: %+v", c.Sheet)
	}

	// A sheet of directions: one cell for all frames, the pivot at the same place in each, and the sidecar repeating the -json frames.
	sheetPath := filepath.Join(dir, "out", "arrow-dirs.png")
	s := runRotsprite(t, in, "-angles", "0:360:45", "-columns", "3", "-pivot", "1,2.5", "-o", sheetPath)
	if s.Meta != filepath.Join(dir, "out", "arrow-dirs.json") || len(s.Sheet.Frames) != 8 {
		t.Fatalf("meta %q, %d frames", s.Meta, len(s.Sheet.Frames))
	}
	if s.Sheet.Width != 3*s.Sheet.CellW || s.Sheet.Height != 3*s.Sheet.CellH || s.Sheet.Pivot.X != 1-float64(s.Sheet.Origin.X) || s.Sheet.Pivot.Y != 2.5-float64(s.Sheet.Origin.Y) {
		t.Fatalf("sheet %+v", s.Sheet)
	}
	for i, f := range s.Sheet.Frames {
		if f.Angle != float64(i)*45 || f.X != (i%3)*s.Sheet.CellW || f.Y != (i/3)*s.Sheet.CellH || f.W != s.Sheet.CellW || f.H != s.Sheet.CellH {
			t.Errorf("frame %d: %+v", i, f)
		}
	}
	var side RotspriteSheet
	if err := json.Unmarshal(read(t, s.Meta), &side); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(side, s.Sheet) || side.Image != "arrow-dirs.png" || side.Source != "arrow.png" {
		t.Errorf("sidecar %+v\nreport %+v", side, s.Sheet)
	}
	sheet := readPNG(t, sheetPath)
	if sheet.Rect.Dx() != s.Sheet.Width || sheet.Rect.Dy() != s.Sheet.Height {
		t.Errorf("sheet is %v", sheet.Rect)
	}
	// The first frame is the arrow itself, unturned, at the pivot's place in the cell.
	for y := 0; y < 5; y++ {
		for x := 0; x < 9; x++ {
			if got, want := sheet.NRGBAAt(x-s.Sheet.Origin.X, y-s.Sheet.Origin.Y), src.NRGBAAt(x, y); got != want && want.A != 0 {
				t.Fatalf("frame 0 pixel %d,%d is %v, want %v", x, y, got, want)
			}
		}
	}
	// Every colour on the sheet is one of the arrow's.
	pal := map[color.NRGBA]bool{{}: true}
	for y := 0; y < 5; y++ {
		for x := 0; x < 9; x++ {
			if c := src.NRGBAAt(x, y); c.A != 0 {
				pal[c] = true
			}
		}
	}
	for y := 0; y < sheet.Rect.Dy(); y++ {
		for x := 0; x < sheet.Rect.Dx(); x++ {
			if c := sheet.NRGBAAt(x, y); !pal[c] {
				t.Fatalf("sheet pixel %d,%d has new colour %v", x, y, c)
			}
		}
	}

	// A list of angles works as the range does.
	l := runRotsprite(t, in, "-angles", "0, 90,22.5", "-o", filepath.Join(dir, "list.png"))
	if got := []float64{l.Sheet.Frames[0].Angle, l.Sheet.Frames[1].Angle, l.Sheet.Frames[2].Angle}; !reflect.DeepEqual(got, []float64{0, 90, 22.5}) || l.Sheet.Height != l.Sheet.CellH {
		t.Errorf("list: %v, %+v", got, l.Sheet)
	}
}

func TestRotspriteUsage(t *testing.T) {
	dir := t.TempDir()
	in, _ := writeArrow(t, dir)
	for _, args := range [][]string{
		{in},
		{in, "-angle", "10", "-angles", "0:90:45"},
		{in, "-angles", "0:90"},
		{in, "-angles", "90:0:45"},
		{in, "-angles", "0:360:0"},
		{in, "-angles", "0:360:0.1"},
		{in, "-angles", "a,b"},
		{in, "-angle", "10", "-columns", "2"},
		{in, "-angle", "10", "-pivot", "3"},
		{in, "-angle", "10", "-tolerance", "300"},
		{in, "-angle", "10", "-o", filepath.Join(dir, "x.jpg")},
		{in, in, "-angle", "10"},
		{filepath.Join(dir, "missing.png"), "-angle", "10"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"rotsprite"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
		if code == ExitOK {
			t.Errorf("rotsprite %v succeeded", args)
			continue
		}
		var doc rotspriteResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OK || doc.Error == "" {
			t.Errorf("rotsprite %v: %v %s", args, err, out.String())
		}
	}
	// A file that is not an image is a usage error naming it.
	bad := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if code := Run([]string{"rotsprite", bad, "-angle", "10"}, bytes.NewReader(nil), &out, &errBuf); code != ExitUsage || !strings.Contains(errBuf.String(), "bad.png") {
		t.Errorf("bad image: exit %d, %s", code, errBuf.String())
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
