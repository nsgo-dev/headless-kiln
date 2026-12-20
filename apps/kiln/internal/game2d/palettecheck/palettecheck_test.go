package palettecheck

import (
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

var defaults = Options{Severity: 1, MinDeltaE: DefaultMinDeltaE}

func mustParse(t *testing.T, src string) *File {
	t.Helper()
	f, err := Parse("test.palette.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func distinct(t *testing.T, colors string) *File {
	t.Helper()
	return mustParse(t, "version: 1\nsets:\n  - name: teams\n    kind: distinct\n    colors: ["+colors+"]\n")
}

// findings returns the checked report's diagnostics, re-parsing src so that their lines are known.
func findings(r *Report, src string) []diag.Diagnostic {
	return Diagnostics(r, "test.palette.yaml", []byte(src))
}

func TestRedGreenConfusableUnderDeuteranopia(t *testing.T) {
	r := Check(distinct(t, "red=#d62728, green=#2ca02c, blue=#1f77b4"), defaults)
	s := r.Sets[0]
	if len(s.Confusable) != 1 {
		t.Fatalf("confusable %+v", s.Confusable)
	}
	c := s.Confusable[0]
	if c.A != "red" || c.B != "green" || len(c.Visions) != 1 || c.Visions[0].Vision != "deuteranopia" || c.Visions[0].DeltaE < 4 || c.Visions[0].DeltaE > 6 {
		t.Errorf("confusion %+v, want red and green about 4.8 apart under deuteranopia only", c)
	}
	if got := s.Closest[0]; got.Vision != "normal" || got.DeltaE < 40 {
		t.Errorf("normal vision closest %+v", got)
	}
	if !s.Fixed || len(s.Fixes) != 1 || s.Fixes[0].Name != "green" || s.Fixes[0].From != "#2ca02c" {
		t.Fatalf("fixes %+v, fixed %v: want green moved alone", s.Fixes, s.Fixed)
	}
	ds := Diagnostics(r, "", nil)
	if len(ds) != 1 || ds[0].Code != diag.CodePaletteConfusable || ds[0].Severity != diag.Error || !strings.Contains(ds[0].Message, "under deuteranopia") || !strings.Contains(ds[0].Fix, s.Fixes[0].To) {
		t.Errorf("diagnostics %+v", ds)
	}
}

func TestOkabeItoPasses(t *testing.T) {
	r := Check(distinct(t, `"#0072b2", "#e69f00", "#f0e442", "#009e73", "#cc79a7", "#56b4e9"`), defaults)
	s := r.Sets[0]
	if s.Failed() || len(s.Fixes) != 0 || !s.Fixed || len(findings(r, "")) != 0 {
		t.Fatalf("Okabe-Ito failed: %+v", s)
	}
	for _, c := range s.Closest {
		if c.DeltaE < 11 {
			t.Errorf("closest under %s is %g", c.Vision, c.DeltaE)
		}
	}
	if !slices.Equal(r.Visions, []string{"normal", "protanopia", "deuteranopia", "tritanopia"}) {
		t.Errorf("visions %v", r.Visions)
	}
}

func TestAchromatopsiaAndSeverity(t *testing.T) {
	// Okabe-Ito's orange and sky blue have the same luminance, so they pass the dichromacies and fail without colour.
	f := distinct(t, "orange=#e69f00, sky=#56b4e9")
	if Check(f, defaults).Sets[0].Failed() {
		t.Fatal("orange and sky blue fail the default visions")
	}
	all := defaults
	all.Visions = colora11y.Visions
	s := Check(f, all).Sets[0]
	if len(s.Confusable) != 1 || s.Confusable[0].Visions[0].Vision != "achromatopsia" || !s.Fixed {
		t.Errorf("achromatopsia: %+v", s)
	}
	red := distinct(t, "red=#d62728, green=#2ca02c")
	full := Check(red, defaults).Sets[0].Closest[2]
	mild := defaults
	mild.Severity = 0.5
	half := Check(red, mild).Sets[0].Closest[2]
	if full.Vision != "deuteranopia" || half.DeltaE <= full.DeltaE {
		t.Errorf("deuteranopia at half severity %g is not farther apart than at full %g", half.DeltaE, full.DeltaE)
	}
}

const hud = `version: 1
sets:
  - name: hud
    kind: contrast
    pairs:
      - {name: score, fg: "#ffffff", bg: "#f5a623"}
      - {name: label, fg: "#000000", bg: "#ffffff"}
      - {name: banner, fg: "#ffffff", bg: "#e8590c", large: true}
      - {name: ghost, fg: "#c0c0c0cc", bg: "#595959"}
`

func TestContrastPassAndFail(t *testing.T) {
	r := Check(mustParse(t, hud), defaults)
	ps := r.Sets[0].Pairs
	if len(ps[0].Low) != 4 || ps[0].Target != 4.5 || ps[0].Ratios[0].Ratio > 2.2 {
		t.Errorf("white on amber %+v", ps[0])
	}
	if len(ps[1].Low) != 0 || ps[1].Ratios[0].Ratio != 21 || ps[1].Fix != "" {
		t.Errorf("black on white %+v", ps[1])
	}
	// White on #e8590c is 3.5:1: too low for text, enough for large text under normal vision.
	if ps[2].Target != 3 || slices.Contains(ps[2].Low, "normal") {
		t.Errorf("large white on orange %+v", ps[2])
	}
	if len(ps[3].Low) == 0 || ps[3].Fix == "" || !strings.HasSuffix(ps[3].Fix, "cc") {
		t.Errorf("translucent white %+v: want a fix that keeps its alpha", ps[3])
	}
	ds := findings(r, hud)
	var low int
	for _, d := range ds {
		if d.Code == diag.CodePaletteLowContrast {
			low++
		}
		if d.Field == "sets[0].pairs[0].fg" && d.Line != 6 {
			t.Errorf("score's finding is on line %d, want 6", d.Line)
		}
	}
	if low < 2 {
		t.Errorf("diagnostics %+v", ds)
	}
}

// TestFixesPass applies every suggested fix and checks the file again: it must pass.
func TestFixesPass(t *testing.T) {
	src := hud + `  - name: gems
    kind: distinct
    colors: [ruby=#d62728, emerald=#2ca02c, topaz=#ff7f0e, amber=#ffaa00, jade=#33a02c]
`
	o := defaults
	f := mustParse(t, src)
	r := Check(f, o)
	for _, s := range r.Sets {
		if !s.Failed() || !s.Fixed || len(s.Fixes) == 0 {
			t.Fatalf("set %s: failed %v, fixed %v, fixes %+v", s.Name, s.Failed(), s.Fixed, s.Fixes)
		}
	}
	out, err := Marshal(Fixed(f, r))
	if err != nil {
		t.Fatal(err)
	}
	again := Check(mustParse(t, string(out)), o)
	for _, s := range again.Sets {
		if s.Failed() {
			t.Errorf("fixed set %s still fails: %+v %+v\n%s", s.Name, s.Confusable, s.Pairs, out)
		}
	}
	if !strings.Contains(string(out), "ruby=#d62728") {
		t.Errorf("the fix moved the first colour or dropped its name:\n%s", out)
	}
}

func TestFixDistinctNoFix(t *testing.T) {
	// Nine near-identical greys cannot all be 60 apart in CIEDE2000.
	f := distinct(t, "808080, 818181, 828282, 838383, 848484, 858585, 868686, 878787, 888888")
	f.Sets[0].MinDeltaE = 60
	s := Check(f, defaults).Sets[0]
	if s.Fixed || !s.Failed() {
		t.Errorf("fixed %v", s.Fixed)
	}
}

func TestParseErrors(t *testing.T) {
	for _, c := range []struct{ src, field string }{
		{"version: 2\nsets: []\n", "version"},
		{"version: 1\nsets: []\n", "sets"},
		{"version: 1\nsets:\n  - {name: a, kind: rainbow}\n", "sets[0].kind"},
		{"version: 1\nsets:\n  - {name: a, kind: distinct, colors: ['#ff0000']}\n", "sets[0].colors"},
		{"version: 1\nsets:\n  - {name: a, kind: distinct, colors: ['#ff0000', 'nothex']}\n", "sets[0].colors[1]"},
		{"version: 1\nsets:\n  - {name: a, kind: distinct, colors: ['x=#ff0000', 'x=#00ff00']}\n", "sets[0].colors[1]"},
		{"version: 1\nsets:\n  - {name: a, kind: distinct, colors: ['#ff0000', '#00ff00'], ratio: 3}\n", "sets[0].kind"},
		{"version: 1\nsets:\n  - {name: a, kind: contrast, pairs: [{fg: '#fff', bg: '#000000'}]}\n", "sets[0].pairs[0].fg"},
		{"version: 1\nsets:\n  - {name: a, kind: contrast, pairs: [{fg: '#ffffff', bg: '#00000080'}]}\n", "sets[0].pairs[0].bg"},
		{"version: 1\nsets:\n  - {name: a, kind: contrast, ratio: 30, pairs: [{fg: '#ffffff', bg: '#000000'}]}\n", "sets[0].ratio"},
		{"version: 1\nsets:\n  - {name: a, kind: contrast, pairs: [{fg: '#ffffff', bg: '#000000'}]}\n  - {name: a, kind: contrast, pairs: [{fg: '#ffffff', bg: '#000000'}]}\n", "sets[1].name"},
	} {
		_, err := Parse("p.palette.yaml", []byte(c.src))
		e, ok := loaderr.As(err)
		if !ok || e.Field != c.field || e.Line == 0 {
			t.Errorf("%q: %v, want an error at %s", c.src, err, c.field)
		}
	}
	if _, err := Parse("p.palette.yaml", []byte("version: 1\nsets: []\ncolour: red\n")); err == nil {
		t.Error("an unknown key parses")
	}
}

func TestExtract(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	next := 0
	put := func(n int, c color.NRGBA) {
		for range n {
			img.SetNRGBA(next%10, next/10, c)
			next++
		}
	}
	put(40, color.NRGBA{200, 30, 30, 255})
	put(30, color.NRGBA{30, 160, 40, 255})
	put(5, color.NRGBA{30, 60, 200, 255})
	put(10, color.NRGBA{255, 255, 255, 100}) // under half opaque, left out, as the transparent rest is
	got := Extract(img, 2)
	if len(got) != 2 || got[0].Name != "#c81e1e" || got[1].Name != "#1ea028" {
		t.Errorf("Extract = %+v", got)
	}
	if all := Extract(img, 8); len(all) != 3 {
		t.Errorf("Extract(8) = %+v", all)
	}
}

func TestSpecExampleChecks(t *testing.T) {
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	p := mustParse(t, f.Example)
	r := Check(p, defaults)
	if len(r.Sets) != 2 || !r.Sets[0].Failed() || !r.Sets[1].Failed() {
		t.Errorf("the example shows no finding: %+v", r.Sets)
	}
}

// TestSwatchGolden holds a tiny label-free sheet: a distinct set with a confusable pair and its fix beside it, and a contrast set with a failing pair and its fix, under the four default visions.
func TestSwatchGolden(t *testing.T) {
	src := `version: 1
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
	r := Check(mustParse(t, src), defaults)
	img := Swatch(r, SwatchOptions{W: 5, H: 3, Gap: 1, Pad: 1})
	if b := img.Bounds(); b.Dx() > 64 || b.Dy() > 36 {
		t.Fatalf("sheet is %v, over 64x36", b.Size())
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "swatch.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
	if full := Swatch(r, DefaultSwatch); full.Bounds().Dx() < 200 {
		t.Errorf("labelled sheet is %v", full.Bounds().Size())
	}
}
