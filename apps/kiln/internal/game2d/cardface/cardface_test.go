package cardface

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	xdraw "golang.org/x/image/draw"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

func readDeck(t *testing.T, path string) (*deck.CardSet, []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	set, err := deck.ParseCardSet(data)
	if err != nil {
		t.Fatal(err)
	}
	return set, data
}

func parse(t *testing.T, src string) *Layout {
	t.Helper()
	l, err := ParseLayout("t.cardface.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// build draws the sample deck through layout source src, from the testdata directory.
func build(t *testing.T, src string, o Options) *Result {
	t.Helper()
	set, data := readDeck(t, filepath.Join("testdata", "starter.yaml"))
	o.Layout, o.LayoutFile, o.LayoutData, o.BaseDir = parse(t, src), "t.cardface.yaml", []byte(src), "testdata"
	o.Deck, o.DeckFile, o.DeckData = set, "starter.yaml", data
	if o.Art == nil {
		o.Art = fakeModels
	}
	res, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// fakeModels loads images, and stands in for kiln's renderer with a flat disc for a model file.
func fakeModels(path string, w, h int) (image.Image, []diag.Diagnostic, error) {
	if !strings.HasSuffix(path, ".cad.yaml") {
		return LoadImage(path, w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fill(img, ShapeCircle, frect{0, 0, float64(w), float64(h)}.inset(float64(min(w, h))/6), 0, color.NRGBA{0x9a, 0x6a, 0x3a, 255})
	return img, nil, nil
}

func sampleLayout(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sample.cardface.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func codes(ds []diag.Diagnostic, code string) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, d := range ds {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func TestParseLayoutErrors(t *testing.T) {
	tests := []struct {
		name, src, field string
		line             int
	}{
		{"version", "version: 2\n", "version", 1},
		{"unknown key", "version: 1\nsise: [1, 2]\n", "sise", 2},
		{"size", "version: 1\nsize: [10, 350]\n", "size", 2},
		{"colour", "version: 1\nbackground: blue\n", "background", 2},
		{"frame by", "version: 1\nframe:\n  by: faction\n", "frame.by", 3},
		{"colours without by", "version: 1\nframe:\n  colors: {rare: '#ffffff'}\n", "frame.colors", 3},
		{"rect outside", "version: 1\nboxes:\n  - {text: '{name}', rect: [200, 10, 80, 20]}\n", "boxes[0].rect", 3},
		{"unknown field", "version: 1\nboxes:\n  - {text: '{nmae}', rect: [0, 0, 80, 20]}\n", "boxes[0].text", 3},
		{"unclosed brace", "version: 1\nboxes:\n  - {text: '{name', rect: [0, 0, 80, 20]}\n", "boxes[0].text", 3},
		{"unknown filter", "version: 1\nboxes:\n  - {text: '{name|shout}', rect: [0, 0, 80, 20]}\n", "boxes[0].text", 3},
		{"unknown effect op", "version: 1\nboxes:\n  - {text: '{effects.heal.amount}', rect: [0, 0, 80, 20]}\n", "boxes[0].text", 3},
		{"repeated box", "version: 1\nboxes:\n  - {name: a, text: x, rect: [0, 0, 80, 20]}\n  - {name: a, text: y, rect: [0, 0, 80, 20]}\n", "boxes[1].name", 4},
		{"size range", "version: 1\nboxes:\n  - {text: x, rect: [0, 0, 80, 20], size: [20, 10]}\n", "boxes[0].size", 3},
		{"shape", "version: 1\nboxes:\n  - {text: x, rect: [0, 0, 80, 20], shape: star}\n", "boxes[0].shape", 3},
		{"art fit", "version: 1\nart: {rect: [0, 0, 80, 20], path: a.png, fit: stretch}\n", "art.fit", 2},
		{"override name", "version: 1\ncards:\n  strike: {Bad-Key: x}\n", "cards.strike.Bad-Key", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseLayout("t.cardface.yaml", []byte(tt.src))
			e, ok := loaderr.As(err)
			if !ok {
				t.Fatalf("err = %v, want a located error", err)
			}
			if e.File != "t.cardface.yaml" || e.Line != tt.line || (tt.field != "" && e.Field != tt.field) {
				t.Errorf("error at %s:%d field %q (%v), want line %d field %q", e.File, e.Line, e.Field, err, tt.line, tt.field)
			}
		})
	}
}

func TestDefaultLayoutAndFormat(t *testing.T) {
	l, src := DefaultLayout()
	if l.Size != [2]int{DefaultWidth, DefaultHeight} || len(l.Boxes) == 0 || l.Back == nil {
		t.Fatalf("default layout %+v", l)
	}
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	if f.Example != string(src) || !strings.Contains(formspec.Spec(f), "maxLines") {
		t.Error("the format's example is not the default layout, or its spec misses keys")
	}
	// A layout may name a field only the cards overrides declare.
	parse(t, "version: 1\nboxes:\n  - {text: '{flavor}', rect: [0, 0, 80, 20]}\ncards:\n  strike: {flavor: x}\n")
}

func TestRulesAndTemplates(t *testing.T) {
	set, _ := readDeck(t, filepath.Join("testdata", "starter.yaml"))
	want := map[string]string{
		"strike":    "Deal 6 damage.",
		"defend":    "Gain 5 Block.\nRetain.",
		"prepare":   "Draw 2 cards. Gain 1 Weak.\nExhaust.",
		"cataclysm": "Deal 12 damage to ALL enemies 2 times. Apply 2 Vulnerable.\nExhaust.",
	}
	for i := range set.Cards {
		if w, ok := want[set.Cards[i].ID]; ok {
			if got := RulesText(&set.Cards[i]); got != w {
				t.Errorf("%s rules = %q, want %q", set.Cards[i].ID, got, w)
			}
		}
	}
	if got := effectText(deck.Effect{Op: "apply", Args: map[string]any{"status": "poison"}}, "one_enemy"); got != "Apply 1 Poison." {
		t.Errorf("apply without stacks = %q", got)
	}
	if got := effectText(deck.Effect{Op: "damage"}, ""); got != "Damage." {
		t.Errorf("damage without amount = %q", got)
	}
	l := parse(t, "version: 1\ncards:\n  strike: {flavor: x}\n")
	tpl, err := l.parseTemplate("x", "{{{type|upper}}} {target|title}: {effects.damage.amount}/{flavor}")
	if err != nil {
		t.Fatal(err)
	}
	f, err := cardFields(&set.Cards[0], "Strike", func(s string) string { return s }, map[string]string{"flavor": "Swing."})
	if err != nil {
		t.Fatal(err)
	}
	if got := tpl.expand(f); got != "{ATTACK} One Enemy: 6/Swing." {
		t.Errorf("expand = %q", got)
	}
}

func TestWrapAndShrink(t *testing.T) {
	src := `version: 1
boxes:
  - {name: rules, text: '{rules}', rect: [20, 200, 210, 60], size: [6, 20]}
`
	res := build(t, src, Options{})
	sizes := map[string]BoxReport{}
	for _, f := range res.Faces {
		sizes[f.ID] = f.Report.Boxes[0]
	}
	short, long := sizes["strike"], sizes["cataclysm"]
	if short.Size != 20 || short.Lines != 1 || short.Overflow {
		t.Errorf("a short rule should fit at the maximum size on one line: %+v", short)
	}
	if long.Size >= short.Size || long.Lines < 2 || long.Overflow {
		t.Errorf("a long rule should wrap and shrink to fit: %+v", long)
	}
	if len(codes(res.Diagnostics, diag.CodeCardfaceOverflow)) != 0 {
		t.Errorf("unexpected overflow: %v", res.Diagnostics)
	}
}

func TestOverflowDiagnostic(t *testing.T) {
	src := `version: 1
boxes:
  - {name: title, text: '{name}', rect: [10, 10, 230, 30]}
  - {name: rules, text: '{rules}', rect: [20, 200, 60, 16], size: [10, 12]}
  - {name: soft, text: '{rules}', rect: [20, 240, 60, 16], size: [10, 12], overflow: warn}
`
	res := build(t, src, Options{Only: []string{"cataclysm", "strike"}})
	if len(res.Faces) != 2 || res.Faces[0].ID != "strike" {
		t.Fatalf("faces %v, want strike then cataclysm in the deck's order", len(res.Faces))
	}
	var hard, soft []diag.Diagnostic
	for _, d := range codes(res.Diagnostics, diag.CodeCardfaceOverflow) {
		if d.File != "t.cardface.yaml" || d.Stage != diag.StageBuild {
			t.Errorf("overflow not located in the layout: %s", d)
		}
		switch d.Field {
		case "boxes[1]":
			hard = append(hard, d)
			if d.Line != 4 || d.Severity != diag.Error {
				t.Errorf("hard overflow %s, want an error at line 4", d)
			}
		case "boxes[2]":
			soft = append(soft, d)
			if d.Line != 5 || d.Severity != diag.Warning {
				t.Errorf("soft overflow %s, want a warning at line 5", d)
			}
		}
	}
	if len(hard) != 2 || len(soft) != 2 || hard[0].Object != "cataclysm" || hard[1].Object != "strike" {
		t.Errorf("overflows hard %v soft %v, want one each per card", hard, soft)
	}
	if !diag.HasErrors(res.Diagnostics) {
		t.Error("an overflow under the fail rule should be an error")
	}

	// The built-in layout points a finding at the card in the deck instead.
	set, data := readDeck(t, filepath.Join("testdata", "starter.yaml"))
	l, ldata := DefaultLayout()
	res2, err := Build(Options{Layout: l, LayoutData: ldata, BaseDir: "testdata", Deck: set, DeckFile: "starter.yaml", DeckData: data, Only: []string{"defend"}})
	if err != nil {
		t.Fatal(err)
	}
	ds := codes(res2.Diagnostics, diag.CodeCardfaceArtMissing)
	if len(ds) != 1 || ds[0].File != "starter.yaml" || ds[0].Field != "cards[2]" || ds[0].Line != 25 {
		t.Errorf("built-in layout art finding %v, want starter.yaml cards[2] at line 25", ds)
	}
}

func TestFrameColourByField(t *testing.T) {
	res := build(t, sampleLayout(t), Options{})
	want := map[string]color.NRGBA{"strike": {0x7d, 0x7d, 0x7d, 255}, "defend": {0x4a, 0x7b, 0xb7, 255}, "prepare": {0x3f, 0x9e, 0x5a, 255}, "cataclysm": {0xc9, 0x96, 0x2b, 255}}
	for _, f := range res.Faces {
		w, ok := want[f.ID]
		if !ok {
			continue
		}
		if got := f.Image.NRGBAAt(3, 175); got != w {
			t.Errorf("%s frame pixel %v, want %v", f.ID, got, w)
		}
		if f.Report.Frame != "#"+hexRGB(w) {
			t.Errorf("%s report frame %s, want #%s", f.ID, f.Report.Frame, hexRGB(w))
		}
		if corner := f.Image.NRGBAAt(0, 0); corner.A != 0 {
			t.Errorf("%s corner is not cut round: %v", f.ID, corner)
		}
	}
	// keywords takes the first keyword with a colour.
	res = build(t, "version: 1\nframe:\n  by: keywords\n  colors: {exhaust: '#ff0000'}\n", Options{Only: []string{"prepare", "strike"}})
	if got := res.Faces[1].Image.NRGBAAt(3, 175); got != (color.NRGBA{255, 0, 0, 255}) || res.Faces[0].Report.Frame != "#"+hexRGB(color.NRGBA{0x5c, 0x5c, 0x5c, 255}) {
		t.Errorf("keyword frame %v, default %s", got, res.Faces[0].Report.Frame)
	}
}

func hexRGB(c color.NRGBA) string {
	const digits = "0123456789abcdef"
	var b []byte
	for _, v := range []uint8{c.R, c.G, c.B} {
		b = append(b, digits[v>>4], digits[v&15])
	}
	return string(b)
}

func TestArtAndStrings(t *testing.T) {
	var asked []string
	loader := func(path string, w, h int) (image.Image, []diag.Diagnostic, error) {
		asked = append(asked, filepath.ToSlash(path))
		if strings.HasSuffix(path, ".cad.yaml") {
			img := image.NewNRGBA(image.Rect(0, 0, w, h))
			img.Pix[3] = 255
			return img, []diag.Diagnostic{{Severity: diag.Info, Code: diag.CodeObjectSkipped, Message: "model"}}, nil
		}
		return LoadImage(path, w, h)
	}
	res := build(t, sampleLayout(t), Options{Art: loader})
	if res.Locale != "en" || res.Faces[0].Report.Boxes[0].Text != "Strike" {
		t.Errorf("locale %s, title %+v", res.Locale, res.Faces[0].Report.Boxes[0])
	}
	if want := []string{"testdata/art/strike.png", "testdata/art/shield.cad.yaml", "testdata/art/prepare.png"}; strings.Join(asked, " ") != strings.Join(want, " ") {
		t.Errorf("loaded %v, want %v: strike_plus shares strike's art and cataclysm has none", asked, want)
	}
	missing := codes(res.Diagnostics, diag.CodeCardfaceArtMissing)
	if len(missing) != 1 || missing[0].Object != "cataclysm" || missing[0].Field != "art.path" || missing[0].Line != 9 || missing[0].Severity != diag.Warning {
		t.Errorf("missing art %v, want cataclysm at art.path line 9", missing)
	}
	if len(codes(res.Diagnostics, diag.CodeObjectSkipped)) != 1 {
		t.Error("the loader's findings are not passed on")
	}
	for _, f := range res.Faces {
		if f.Report.ArtMissing != (f.ID == "cataclysm") {
			t.Errorf("%s artMissing %v", f.ID, f.Report.ArtMissing)
		}
	}

	// A locale without a name falls back to the key and warns; an unknown card in the overrides warns.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fr.csv"), []byte("key,fr\ncard.strike,Frappe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res = build(t, "version: 1\nboxes:\n  - {text: '{name}', rect: [0, 0, 200, 30]}\ncards:\n  ghost: {flavor: boo}\n", Options{Strings: []string{filepath.Join(dir, "fr.csv")}, Only: []string{"strike", "defend"}})
	if res.Locale != "fr" || res.Faces[0].Report.Boxes[0].Text != "Frappe" || res.Faces[1].Report.Boxes[0].Text != "card.defend" {
		t.Errorf("names %+v %+v in %s", res.Faces[0].Report.Boxes, res.Faces[1].Report.Boxes, res.Locale)
	}
	if ds := codes(res.Diagnostics, diag.CodeCardfaceMissingString); len(ds) != 1 || ds[0].Field != "cards[2].name" || ds[0].Line != 26 {
		t.Errorf("missing string %v, want cards[2].name at line 26", ds)
	}
	if ds := codes(res.Diagnostics, diag.CodeCardfaceUnknownCard); len(ds) != 1 || ds[0].Line != 5 {
		t.Errorf("unknown card %v, want line 5", ds)
	}
	// A rune no font has is an error.
	res = build(t, "version: 1\nboxes:\n  - {text: '{name} 中', rect: [0, 0, 200, 30]}\n", Options{Only: []string{"strike"}})
	if ds := codes(res.Diagnostics, diag.CodeCardfaceMissingGlyph); len(ds) != 1 || ds[0].Severity != diag.Error || !strings.Contains(ds[0].Message, "U+4E2D") {
		t.Errorf("missing glyph %v", ds)
	}
}

func TestBuildRefuses(t *testing.T) {
	set, _ := readDeck(t, filepath.Join("testdata", "starter.yaml"))
	l := parse(t, "version: 1\n")
	if _, err := Build(Options{Layout: l, Deck: set, Only: []string{"nope"}}); err == nil {
		t.Error("an unknown -cards id should fail")
	}
	bad := *set
	bad.Cards = append([]deck.Definition{{ID: "back"}}, set.Cards...)
	if _, err := Build(Options{Layout: l, Deck: &bad}); err == nil {
		t.Error("a card named back should fail")
	}
	if _, err := Build(Options{Layout: parse(t, "version: 1\nstrings: [missing.csv]\n"), Deck: set, BaseDir: t.TempDir()}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing string table: %v", err)
	}
}

func TestDeterministicAndGolden(t *testing.T) {
	a := build(t, sampleLayout(t), Options{})
	b := build(t, sampleLayout(t), Options{})
	for i := range a.Faces {
		if !bytes.Equal(a.Faces[i].Image.Pix, b.Faces[i].Image.Pix) {
			t.Errorf("%s differs between runs", a.Faces[i].ID)
		}
	}
	if !bytes.Equal(a.Back.Pix, b.Back.Pix) {
		t.Error("the back differs between runs")
	}
	// The golden is three faces side by side, scaled down to fit 64x36: 63x30.
	strip := image.NewNRGBA(image.Rect(0, 0, 63, 30))
	for i, id := range []string{"strike", "prepare", "cataclysm"} {
		for _, f := range a.Faces {
			if f.ID == id {
				xdraw.CatmullRom.Scale(strip, image.Rect(i*21, 0, i*21+21, 30), f.Image, f.Image.Rect, xdraw.Src, nil)
			}
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "faces.png"), strip, gametest.GoldenTolerance{Channel: 8, MaxRatio: 0.02})
}

func TestPrint(t *testing.T) {
	res := build(t, sampleLayout(t), Options{})
	sheets, err := res.Print(PrintOptions{DPI: 100, BleedMM: 3, Paper: "a4"})
	if err != nil {
		t.Fatal(err)
	}
	// 63x88 mm at 100 dpi is 248x346 with 12 px of bleed; A4 is 827x1169 with 39 px margins.
	if sheets.CardPx != [2]int{248, 346} || sheets.BleedPx != 12 || sheets.Columns != 2 || sheets.Rows != 2 {
		t.Fatalf("grid %+v", sheets)
	}
	if len(sheets.Faces) != 2 || len(sheets.Backs) != 2 {
		t.Fatalf("%d face pages and %d back pages for 5 cards, want 2 and 2", len(sheets.Faces), len(sheets.Backs))
	}
	p := sheets.Faces[0]
	if p.Rect.Dx() != 827 || p.Rect.Dy() != 1169 {
		t.Fatalf("page %v", p.Rect)
	}
	cellW, cellH := 248+24, 346+24
	x0, y0 := (827-2*cellW)/2, (1169-2*cellH)/2
	// The bleed repeats the card's edge: the frame colour reaches the cell's corner.
	if got := p.NRGBAAt(x0, y0); got != (color.NRGBA{0x7d, 0x7d, 0x7d, 255}) {
		t.Errorf("bleed corner %v, want strike's frame", got)
	}
	// A crop mark sits above the first trim line, a gap away from the grid.
	if got := p.NRGBAAt(x0+12, y0-6); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("crop mark pixel %v, want black", got)
	}
	if got := p.NRGBAAt(x0+12+20, y0-6); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("between crop marks %v, want paper", got)
	}
	// The second page holds the fifth card alone, at the top left; its back is mirrored to the top right.
	if got := sheets.Faces[1].NRGBAAt(x0+cellW+cellW/2, y0+cellH/2); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("empty cell %v, want paper", got)
	}
	if got := sheets.Backs[1].NRGBAAt(x0+cellW/2, y0+cellH/2); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("mirrored back left cell %v, want paper", got)
	}
	if got := sheets.Backs[1].NRGBAAt(x0+cellW+5, y0+5); got.A != 255 || got == (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("mirrored back right cell %v, want the back", got)
	}

	if _, err := res.Print(PrintOptions{DPI: 300, BleedMM: 3, Paper: "postcard"}); err == nil {
		t.Error("an unknown paper should fail")
	}
	square := build(t, "version: 1\nsize: [300, 300]\n", Options{Only: []string{"strike"}})
	if _, err := square.Print(PrintOptions{DPI: 300, BleedMM: 3}); err == nil || !strings.Contains(err.Error(), "trim") {
		t.Errorf("a square card with a poker trim: %v", err)
	}

	for _, tt := range []struct {
		in   string
		want float64
	}{{"3mm", 3}, {"3", 3}, {"0.5cm", 5}, {"0.125in", 3.175}, {"72pt", 25.4}} {
		if got, err := ParseMM(tt.in); err != nil || math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("ParseMM(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
	if _, err := ParseMM("3furlongs"); err == nil {
		t.Error("an unknown unit should fail")
	}

	path := filepath.Join(t.TempDir(), "p.png")
	if err := WritePNGDPI(path, sheets.Faces[1], 300); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[37:41]) != "pHYs" || data[49] != 1 || data[41] != 0 || data[42] != 0 || data[43] != 0x2e || data[44] != 0x23 {
		t.Errorf("pHYs chunk % x, want 11811 pixels per metre", data[33:54])
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Errorf("the PNG with pHYs does not decode: %v", err)
	}
}

// TestCardSetPresentation draws a card set whose cards carry their own rules text, flavour, attributes and art, which deck.ParseCardSet reads since NSGo Game 4145: the text fills its placeholders from the effects, the flavour and attributes are template fields and the art resolves against the card set's directory, while the layout's cards still override them.
func TestCardSetPresentation(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cards", "pics"), 0o755); err != nil {
		t.Fatal(err)
	}
	art, err := os.ReadFile(filepath.Join("testdata", "art", "strike.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cards", "pics", "slash.png"), art, 0o644); err != nil {
		t.Fatal(err)
	}
	deckSrc := `version: 1
cards:
  - id: slash
    name: Slash
    cost: 1
    type: attack
    rarity: common
    target: one_enemy
    effects:
      - {op: damage, args: {amount: 7}}
    art: pics/slash.png
    text: Deal {amount} damage twice.
    flavor: Quick and low.
    attrs: {faction: ember}
  - id: guard
    name: Guard
    cost: 1
    type: skill
    rarity: common
    target: self
    effects:
      - {op: block, args: {amount: 5}}
    flavor: Hold.
`
	deckPath := filepath.Join(dir, "cards", "set.yaml")
	if err := os.WriteFile(deckPath, []byte(deckSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := deck.ParseCardSet([]byte(deckSrc))
	if err != nil {
		t.Fatal(err)
	}
	src := `version: 1
art: {rect: [18, 56, 214, 136], path: 'art/{id}.png'}
boxes:
  - {name: rules, text: '{rules}', rect: [26, 212, 198, 60]}
  - {name: flavor, text: '{flavor}', rect: [26, 280, 198, 20]}
  - {name: faction, text: '{attrs.faction}', rect: [26, 310, 198, 20]}
cards:
  guard: {flavor: Stand firm.}
`
	res, err := Build(Options{Layout: parse(t, src), LayoutFile: "t.cardface.yaml", LayoutData: []byte(src), BaseDir: dir, Deck: set, DeckFile: deckPath, DeckData: []byte(deckSrc)})
	if err != nil {
		t.Fatal(err)
	}
	boxes := map[string]map[string]string{}
	for _, f := range res.Faces {
		boxes[f.ID] = map[string]string{}
		for _, b := range f.Report.Boxes {
			boxes[f.ID][b.Name] = b.Text
		}
		if f.ID == "slash" && (f.Report.ArtMissing || filepath.Base(f.Report.Art) != "slash.png") {
			t.Errorf("slash art %q, missing %v", f.Report.Art, f.Report.ArtMissing)
		}
	}
	want := map[string]map[string]string{
		"slash": {"rules": "Deal 7 damage twice.", "flavor": "Quick and low.", "faction": "ember"},
		"guard": {"rules": "Gain 5 Block.", "flavor": "Stand firm."},
	}
	for id, w := range want {
		for name, text := range w {
			if got := boxes[id][name]; got != text {
				t.Errorf("%s %s box %q, want %q", id, name, got, text)
			}
		}
	}
	if _, ok := boxes["guard"]["faction"]; ok {
		t.Errorf("guard has no faction but drew %q", boxes["guard"]["faction"])
	}
}
