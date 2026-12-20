package cmdp

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func runPalettecheck(t *testing.T, want int, args ...string) (PalettecheckResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"palettecheck"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("palettecheck %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc PalettecheckResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

const samplePalette = `version: 1
sets:
  - name: teams
    kind: distinct
    colors: [red=#d62728, green=#2ca02c, blue=#1f77b4]
  - name: hud
    kind: contrast
    pairs:
      - {name: score, fg: "#ffffff", bg: "#f5a623"}
      - {name: label, fg: "#000000", bg: "#ffffff"}
`

func TestPalettecheckFileFixAndSwatch(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "game.palette.yaml")
	if err := os.WriteFile(in, []byte(samplePalette), 0o644); err != nil {
		t.Fatal(err)
	}
	fixed, sheet := filepath.Join(dir, "fixed.palette.yaml"), filepath.Join(dir, "out", "swatch.png")
	doc, raw := runPalettecheck(t, ExitFailed, in, "-fix", fixed, "-swatch", sheet)
	if doc.OK || doc.Report == nil || len(doc.Sets) != 2 || doc.Swatch != sheet || doc.Fix != fixed {
		t.Fatalf("report %s", raw)
	}
	codes := map[string]int{}
	for _, d := range doc.Diagnostics {
		codes[d.Code]++
		if d.File != in || d.Line == 0 {
			t.Errorf("diagnostic without its line: %+v", d)
		}
	}
	if codes[diag.CodePaletteConfusable] != 1 || codes[diag.CodePaletteLowContrast] != 1 {
		t.Errorf("codes %v", codes)
	}
	f, err := os.Open(sheet)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() < 200 {
		t.Fatalf("swatch %v %v", img, err)
	}
	again, raw := runPalettecheck(t, ExitOK, fixed)
	if !again.OK || len(again.Diagnostics) != 0 {
		t.Errorf("the fixed palette still fails: %s", raw)
	}
	// The same input writes the same sheet.
	sheet2 := filepath.Join(dir, "again.png")
	runPalettecheck(t, ExitFailed, in, "-swatch", sheet2)
	a, _ := os.ReadFile(sheet)
	b, _ := os.ReadFile(sheet2)
	if !bytes.Equal(a, b) {
		t.Error("two runs wrote different sheets")
	}
}

func TestPalettecheckColorsAndText(t *testing.T) {
	doc, _ := runPalettecheck(t, ExitOK, "-colors", "#0072b2,#e69f00,#f0e442,#009e73,#cc79a7,#56b4e9")
	if !doc.OK || doc.Input != "-colors" || len(doc.Sets[0].Colors) != 6 {
		t.Errorf("Okabe-Ito: %+v", doc)
	}
	var out, errBuf bytes.Buffer
	code := Run([]string{"palettecheck", "-colors", "red=#d62728,green=#2ca02c", "-visions", "deuteranopia"}, nil, &out, &errBuf)
	text := out.String()
	if code != ExitFailed || !strings.Contains(text, "deuteranopia") || !strings.Contains(text, "too close") || !strings.Contains(text, "fix green: #2ca02c ->") || !strings.Contains(text, "palette-confusable") {
		t.Errorf("exit %d:\n%s%s", code, text, errBuf.String())
	}
}

func TestPalettecheckImage(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			c := color.NRGBA{0xd6, 0x27, 0x28, 255}
			if x >= 4 {
				c = color.NRGBA{0x2c, 0xa0, 0x2c, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	p := filepath.Join(t.TempDir(), "legend.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	doc, raw := runPalettecheck(t, ExitFailed, "-image", p, "-k", "4")
	if len(doc.Sets) != 1 || len(doc.Sets[0].Colors) != 2 || len(doc.Sets[0].Confusable) != 1 {
		t.Errorf("image palette %s", raw)
	}
}

func TestPalettecheckReportAndParseError(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.palette.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nsets:\n  - {name: a, kind: rainbow}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runPalettecheck(t, ExitFailed, bad)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 3 {
		t.Errorf("parse error %+v", doc.Diagnostics)
	}
	sarif := filepath.Join(dir, "p.sarif")
	var out, errBuf bytes.Buffer
	if code := Run([]string{"palettecheck", "-colors", "#d62728,#2ca02c", "-report", "sarif", "-report-out", sarif}, nil, &out, &errBuf); code != ExitFailed {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	data, err := os.ReadFile(sarif)
	if err != nil || !strings.Contains(string(data), "palette-confusable") {
		t.Errorf("sarif %v:\n%s", err, data)
	}
}

func TestPalettecheckUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"a.palette.yaml", "-colors", "#ffffff,#000000"},
		{"-colors", "#ffffff,#000000", "-k", "3"},
		{"-colors", "#ffffff"},
		{"-colors", "#ffffff,#000000", "-severity", "0"},
		{"-colors", "#ffffff,#000000", "-visions", "x-ray"},
		{"-colors", "#ffffff,#000000", "-swatch", "s.jpg"},
		{"-colors", "#ffffff,#000000", "-fix", "f.json"},
		{"-colors", "#ffffff,#000000", "-min-delta-e", "0"},
	} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"palettecheck"}, args...), nil, &out, &errBuf); code != ExitUsage {
			t.Errorf("%v exited %d, want usage: %s", args, code, errBuf.String())
		}
	}
}
