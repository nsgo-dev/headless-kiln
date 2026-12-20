package clitests13

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/text"
	"github.com/nsgo-dev/nsgo/core"
)

// pixelSheet is the 11x4 grid of 8x8 cells that the fontatlas package's tests draw; pixelCharset lists its characters in its order.
var pixelSheet = filepath.Join("..", "game2d", "fontatlas", "testdata", "pixel5x6.png")

const pixelCharset = "32,33,39,44-46,48-58,63,65-90"

func runFontatlas(t *testing.T, wantCode int, args ...string) climatops.FontatlasResult {
	t.Helper()
	args = append([]string{"fontatlas"}, args...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc climatops.FontatlasResult
	if wantCode != clicore.ExitUsage {
		clitest1.DecodeOne(t, stdout, &doc)
	}
	if code != wantCode {
		t.Fatalf("kiln %s: exit %d, want %d %+v\n%s", strings.Join(args, " "), code, wantCode, doc, stderr)
	}
	return doc
}

// TestFontatlasImage builds a bitmap font from the pixel sheet twice through kiln itself: the result names the sheet and its slicing, the files are the same bytes both times, and NSGo Game loads the font from them.
func TestFontatlasImage(t *testing.T) {
	var docs [2]climatops.FontatlasResult
	for i := range docs {
		docs[i] = runFontatlas(t, clicore.ExitOK, "-image", pixelSheet, "-grid", "11x4", "-charset", pixelCharset, "-out-dir", filepath.Join(t.TempDir(), "font"), "-preview", "KILN 42", "-json")
	}
	doc := docs[0]
	if doc.Sheet != pixelSheet || doc.Font != "" || doc.Family != "pixel5x6" || doc.Type != "pixel" || doc.Glyphs != 44 || len(doc.Missing) != 0 || len(doc.Diagnostics) != 0 || doc.EmSize != 8 {
		t.Errorf("result %+v", doc)
	}
	if s := doc.Slicing; s == nil || s.Slicing != "grid" || s.Cells != 44 || s.CellW != 8 || s.LineHeight != 8 || s.Base != 7 || s.SpaceAdvance != 4 {
		t.Errorf("slicing %+v", doc.Slicing)
	}
	for _, f := range [][2]string{{doc.Image, docs[1].Image}, {doc.BMFont, docs[1].BMFont}, {doc.Layout, docs[1].Layout}, {doc.Preview, docs[1].Preview}} {
		if !bytes.Equal(readFile(t, f[0]), readFile(t, f[1])) {
			t.Errorf("%s differs between runs", filepath.Base(f[0]))
		}
	}
	fnt := readFile(t, doc.BMFont)
	if !bytes.Contains(fnt, []byte(`page id=0 file="pixel5x6.png"`)) || !bytes.Contains(fnt, []byte("common lineHeight=8 base=7 ")) || !bytes.Contains(readFile(t, doc.Layout), []byte(`"type": "hardmask"`)) {
		t.Errorf("BMFont file:\n%s", fnt)
	}
	f, err := text.LoadBMFontImage(core.ImageSource{Data: readFile(t, doc.Image)}, fnt)
	if err != nil {
		t.Fatalf("LoadBMFontImage: %v", err)
	}
	if w := f.Measure("KILN 42", text.Options{}).Width; w != 38 {
		t.Errorf("KILN 42 measures %v, want 38", w)
	}
	pf, err := os.Open(doc.Preview)
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	preview, err := png.Decode(pf)
	if err != nil {
		t.Fatal(err)
	}
	// 4x of 38 advances plus a 2 pixel margin each side, and 8 rows plus the margins.
	if b := preview.Bounds(); b.Dx() != 4*42 || b.Dy() != 4*12 {
		t.Errorf("preview %v", b)
	}
}

// TestFontatlasImageCharsetFile reads the characters from a file in the sheet's order, one line per row, with the cells found by their transparent gaps, and reports a charset that does not fit the sheet as an error.
func TestFontatlasImageCharsetFile(t *testing.T) {
	dir := t.TempDir()
	order := filepath.Join(dir, "order.txt")
	if err := os.WriteFile(order, []byte(" !',-.01234\n56789:?ABCD\nEFGHIJKLMNO\nPQRSTUVWXYZ\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runFontatlas(t, clicore.ExitOK, "-image", pixelSheet, "-charset-file", order, "-name", "gaps", "-out-dir", dir, "-json")
	if doc.Glyphs != 44 || doc.Slicing.Slicing != "gaps" || doc.Slicing.Cells != 43 || doc.Slicing.LineHeight != 7 || len(doc.Diagnostics) != 0 {
		t.Errorf("result %+v, slicing %+v", doc, doc.Slicing)
	}
	doc = runFontatlas(t, clicore.ExitFailed, "-image", pixelSheet, "-out-dir", dir, "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeFontatlasGlyphCount || doc.Diagnostics[0].Severity != diag.Error || doc.Diagnostics[0].File != pixelSheet || doc.Diagnostics[0].Field != "cells[43]" {
		t.Errorf("ascii on a 43-cell sheet: %+v", doc.Diagnostics)
	}
	doc = runFontatlas(t, clicore.ExitOK, "-image", pixelSheet, "-grid", "11x4", "-out-dir", dir, "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Severity != diag.Warning || len(doc.Missing) != 95-44 {
		t.Errorf("ascii on the grid: %+v, missing %d", doc.Diagnostics, len(doc.Missing))
	}
}

// TestFontatlasImageRejectsFlags rejects flags that do not go with -image, or need it.
func TestFontatlasImageRejectsFlags(t *testing.T) {
	out := t.TempDir()
	for _, args := range [][]string{
		{"-image", pixelSheet, "-out-dir", out, "font.ttf"},
		{"-image", pixelSheet, "-out-dir", out, "-em-size", "16"},
		{"-image", pixelSheet, "-out-dir", out, "-px-range", "8"},
		{"-image", pixelSheet, "-out-dir", out, "-type", "msdf"},
		{"-image", pixelSheet, "-out-dir", out, "-grid", "11x4", "-cell", "8x8"},
		{"-image", pixelSheet, "-out-dir", out, "-spacing", "1"},
		{"-image", pixelSheet, "-out-dir", out, "-grid", "11"},
		{"-image", pixelSheet, "-out-dir", out, "-separator", "ff00ff"},
		{"-image", pixelSheet, "-out-dir", out, "-letter-spacing", "-1"},
		{"-out-dir", out, "-grid", "11x4", "font.ttf"},
		{"-out-dir", out, "-monospace", "font.ttf"},
		{"-out-dir", out, "-type", "pixel", "font.ttf"},
	} {
		runFontatlas(t, clicore.ExitUsage, args...)
	}
}

// TestFontatlasLabelStyle writes an NSGo Game label style for the pixel font: it names the font's face at its size, parses with NSGo Game, and lays out text with the loaded font as kiln measures it.
func TestFontatlasLabelStyle(t *testing.T) {
	dir := t.TempDir()
	style := filepath.Join(dir, "ui", "hud.labelstyle.yaml")
	doc := runFontatlas(t, clicore.ExitOK, "-image", pixelSheet, "-grid", "11x4", "-charset", pixelCharset, "-out-dir", dir, "-preview", "KILN 42", "-label-style", style, "-label-color", "#ffd040", "-json")
	r := doc.LabelStyle
	if r == nil || r.File != style || r.Font != "pixel5x6" || r.Size != 8 || r.Color != "#ffd040" || r.LineHeight != 8 || r.Base != 7 || r.SampleText != "KILN 42" || r.SampleWidth != 38 {
		t.Fatalf("label style %+v", r)
	}
	data := readFile(t, style)
	parsed, err := resource.ParseAs[*resource.LabelStyle](data)
	if err != nil || parsed.Name != "hud" || parsed.Font != "pixel5x6" || parsed.Size != 8 {
		t.Fatalf("parse %v:\n%s", err, data)
	}
	f, err := text.LoadBMFontImage(core.ImageSource{Data: readFile(t, doc.Image)}, readFile(t, doc.BMFont))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Layout("KILN 42", 0, 0, text.Options{Effects: parsed.Effects(), Scale: parsed.Size / f.Size}); len(got) != 6 || got[5].X+got[5].W > 38 {
		t.Errorf("layout %+v", got)
	}
	for _, args := range [][]string{{"-label-style", filepath.Join(dir, "hud.yaml")}, {"-label-style", style, "-label-color", "nope"}, {"-label-color", "#fff"}} {
		runFontatlas(t, clicore.ExitUsage, append([]string{"-image", pixelSheet, "-grid", "11x4", "-charset", pixelCharset, "-out-dir", dir}, args...)...)
	}
}
