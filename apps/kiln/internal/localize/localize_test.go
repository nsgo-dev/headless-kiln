package localize

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

func regularChain(t *testing.T) *Chain {
	t.Helper()
	f, err := ParseFont("go:regular", goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewChain(f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// sfntWidth measures s in pixels at size straight from the font's advances and kerning, independently of Chain.
func sfntWidth(t *testing.T, ttf []byte, s string, size float64) float64 {
	t.Helper()
	f, err := sfnt.Parse(ttf)
	if err != nil {
		t.Fatal(err)
	}
	var b sfnt.Buffer
	ppem := fixed.Int26_6(f.UnitsPerEm())
	w := 0.0
	var prev sfnt.GlyphIndex
	for i, r := range s {
		gi, err := f.GlyphIndex(&b, r)
		if err != nil || gi == 0 {
			t.Fatalf("no glyph for %q", r)
		}
		if i > 0 {
			if k, err := f.Kern(&b, prev, gi, ppem, font.HintingNone); err == nil {
				w += float64(k)
			}
		}
		adv, _ := f.GlyphAdvance(&b, gi, ppem, font.HintingNone)
		w += float64(adv)
		prev = gi
	}
	return w * size / float64(f.UnitsPerEm())
}

func TestTableFormatsParseAlike(t *testing.T) {
	csvSrc := "key,en,de\nshop.name,Bakery,Bäckerei\nshop.hours,\"Open 8-18, daily\",\"Täglich 8-18 \"\"geöffnet\"\"\"\n"
	poEN := `msgid ""
msgstr ""
"Language: en\n"

msgctxt "shop.name"
msgid "Bakery"
msgstr "Bakery"

msgctxt "shop.hours"
msgid "Open 8-18, daily"
msgstr "Open 8-18, "
"daily"
`
	poDE := `# German
msgid ""
msgstr "Language: de\n"

msgctxt "shop.name"
msgid "Bakery"
msgstr "Bäckerei"

#, fuzzy
msgctxt "shop.stale"
msgid "Old"
msgstr "Alt"

msgctxt "shop.hours"
msgid "Open 8-18, daily"
msgstr "Täglich 8-18 \"geöffnet\""
`
	x12 := `<?xml version="1.0" encoding="UTF-8"?>
<xliff version="1.2" xmlns="urn:oasis:names:tc:xliff:document:1.2">
 <file source-language="en" target-language="de" datatype="plaintext" original="shop">
  <body>
   <trans-unit id="1" resname="shop.name"><source>Bakery</source><target>Bäckerei</target>
    <alt-trans><target>Backstube</target></alt-trans></trans-unit>
   <trans-unit id="shop.hours"><source>Open 8-18, <g id="b">daily</g></source><target>Täglich 8-18 "geöffnet"</target></trans-unit>
  </body>
 </file>
</xliff>`
	x20 := `<xliff xmlns="urn:oasis:names:tc:xliff:document:2.0" version="2.0" srcLang="en" trgLang="de">
 <file id="f1">
  <unit id="u1" name="shop.name"><segment><source>Bakery</source><target>Bäckerei</target></segment></unit>
  <unit id="shop.hours">
   <segment><source>Open 8-18, </source><target>Täglich 8-18 </target></segment>
   <segment><source>daily</source><target>"geöffnet"</target></segment>
  </unit>
 </file>
</xliff>`
	parse := func(name, src string) *Table {
		t.Helper()
		tb, err := ParseTable(name, []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return tb
	}
	want := parse("shop.csv", csvSrc)
	po := parse("en.po", poEN)
	po.Merge(parse("de.po", poDE))
	if po.Locales[1] != "de" || !slices.Contains(po.Keys, "shop.stale") {
		t.Fatalf("po locales %v keys %v", po.Locales, po.Keys)
	}
	if _, ok := po.Lookup("de", "shop.stale"); ok {
		t.Error("a fuzzy message was taken as a translation")
	}
	for name, got := range map[string]*Table{"po": po, "xliff 1.2": parse("shop.xlf", x12), "xliff 2.0": parse("shop.xliff", x20)} {
		if !reflect.DeepEqual(got.Locales, want.Locales) {
			t.Errorf("%s locales = %v, want %v", name, got.Locales, want.Locales)
		}
		for _, loc := range want.Locales {
			for _, k := range want.Keys {
				g, _ := got.Lookup(loc, k)
				w, _ := want.Lookup(loc, k)
				if g != w {
					t.Errorf("%s %s/%s = %q, want %q", name, loc, k, g, w)
				}
			}
		}
	}

	for _, bad := range []struct{ name, src, want string }{
		{"a.csv", "key\nx\n", "header"},
		{"a.csv", "key,en\nx,1\nx,2\n", "repeats"},
		{"a.po", "msgid \"x\"\nmsgstr \"y\\q\"\n", "escape"},
		{"a.xlf", `<xliff version="3.0"></xliff>`, "version"},
		{"a.json", "{}", "unknown"},
	} {
		if _, err := ParseTable(bad.name, []byte(bad.src)); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("ParseTable(%s, %q) err = %v, want %q", bad.name, bad.src, err, bad.want)
		}
	}
}

func TestAutoShrinkPicksLargestFittingSize(t *testing.T) {
	c := regularChain(t)
	st := Style{Width: 120, Height: 40, MinSize: 6, MaxSize: 60, MaxLines: 1, Align: AlignStart}
	fit, err := Layout(c, "Bakery", st)
	if err != nil {
		t.Fatal(err)
	}
	if fit.Overflow || fit.Size >= st.MaxSize || fit.Size < st.MinSize {
		t.Fatalf("fit = %+v", fit)
	}
	if w := sfntWidth(t, goregular.TTF, "Bakery", fit.Size); math.Abs(w-fit.Widths[0]) > 1e-6 || w > st.Width {
		t.Errorf("line width %.4f, measured %.4f, box %g", fit.Widths[0], w, st.Width)
	}
	// One step larger no longer fits, by width or by height.
	next := fit.Size + SizeStep
	f := c.Fonts[0]
	if sfntWidth(t, goregular.TTF, "Bakery", next) <= st.Width && (f.ascent+f.descent)*next <= st.Height {
		t.Errorf("size %g fits too, so %g is not the largest", next, fit.Size)
	}
	one := st
	one.MinSize, one.MaxSize = next, next
	if f2, _ := Layout(c, "Bakery", one); !f2.Overflow {
		t.Errorf("Layout at %g fits, want overflow", next)
	}
	// Text that fits at the maximum keeps it.
	if f3, _ := Layout(c, "a", st); f3.Size != st.MaxSize && (f.ascent+f.descent)*st.MaxSize <= st.Height {
		t.Errorf("size %g, want the maximum", f3.Size)
	}
}

func TestWrapLatinAtSpaces(t *testing.T) {
	c := regularChain(t)
	const size = 20
	w := max(sfntWidth(t, goregular.TTF, "the quick", size), sfntWidth(t, goregular.TTF, "brown fox", size)) + 0.5
	if sfntWidth(t, goregular.TTF, "the quick brown", size) <= w {
		t.Fatal("test width too wide")
	}
	fit, err := Layout(c, "the quick brown fox", Style{Width: w, Height: 200, MinSize: size, MaxSize: size})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"the quick", "brown fox"}; !reflect.DeepEqual(fit.Lines, want) || fit.Overflow {
		t.Errorf("lines = %q (overflow %v), want %q", fit.Lines, fit.Overflow, want)
	}
	// An explicit newline starts a paragraph.
	fit, _ = Layout(c, "a\nb", Style{Width: 200, Height: 200, MinSize: size, MaxSize: size})
	if want := []string{"a", "b"}; !reflect.DeepEqual(fit.Lines, want) {
		t.Errorf("lines = %q, want %q", fit.Lines, want)
	}
}

func TestBreakOpportunities(t *testing.T) {
	for _, tc := range []struct {
		a, b rune
		want bool
	}{
		{'中', '文', true}, {'に', 'ほ', true}, {'カ', 'タ', true}, {'中', 'a', true}, {'a', '中', true},
		{'文', '。', false}, {'文', '、', false}, {'「', '中', false}, {'中', '」', false}, {'カ', 'ー', false}, {'き', 'ょ', false},
		{'a', 'b', false}, {' ', 'a', true}, {'a', ' ', false}, {' ', ' ', false},
		{'한', '국', false}, {'ก', 'ข', false}, {'a', 0x00A0, false}, {0x00A0, 'a', false},
	} {
		if got := canBreak(tc.a, tc.b); got != tc.want {
			t.Errorf("canBreak(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestWrapCJKPerCharacter(t *testing.T) {
	// Go fonts have no CJK glyphs, so the runes are given advances through a stub glyph of one em; the wrapping itself is what is under test.
	c := regularChain(t)
	src := []rune("日本語の文章、改行。")
	p := prepare(c, src, DirAuto)
	for i := range p.glyphs {
		p.glyphs[i], p.ok[i] = glyph{advance: 1}, true
	}
	lines := wrap(c, p, 4)
	var got []string
	for _, l := range lines {
		got = append(got, string(p.runes[l.start:l.end]))
	}
	// Four ems a line, but 、 and 。 may not start one: 章、 and 行。 stay together.
	want := []string{"日本語の", "文章、改", "行。"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

func TestOverflowDetection(t *testing.T) {
	c := regularChain(t)
	fit, err := Layout(c, "Supercalifragilistic", Style{Width: 60, Height: 100, MinSize: 12, MaxSize: 24})
	if err != nil {
		t.Fatal(err)
	}
	if !fit.Overflow || fit.Size != 12 || !strings.Contains(fit.Reason, "no break opportunity") {
		t.Errorf("long word: %+v", fit)
	}
	fit, _ = Layout(c, "one two three four", Style{Width: 60, Height: 100, MinSize: 12, MaxSize: 12, MaxLines: 1})
	if !fit.Overflow || !strings.Contains(fit.Reason, "maxLines 1") {
		t.Errorf("max lines: %+v", fit)
	}
	fit, _ = Layout(c, "one two three four", Style{Width: 60, Height: 20, MinSize: 12, MaxSize: 12})
	if !fit.Overflow || !strings.Contains(fit.Reason, "taller") {
		t.Errorf("height: %+v", fit)
	}
	// The same text fits once the box has room.
	if fit, _ = Layout(c, "one two three four", Style{Width: 60, Height: 100, MinSize: 6, MaxSize: 12, MaxLines: 2}); fit.Overflow {
		t.Errorf("shrinkable: %+v", fit)
	}
}

func TestBidiVisualOrder(t *testing.T) {
	for _, tc := range []struct{ logical, dir, visual string }{
		{"שלום 123", DirRTL, "123 םולש"},
		{"שלום 123", DirAuto, "123 םולש"},
		{"abc אבג def", DirAuto, "abc גבא def"},
		{"abc אבג 12 def", DirLTR, "abc 12 גבא def"},
		{"מחיר 1,250.50 ש", DirRTL, "ש 1,250.50 ריחמ"},
		{"(שלום)", DirRTL, "(םולש)"},
		{"עד 50% הנחה", DirRTL, "החנה 50% דע"},
		{"عدد 45", DirAuto, "45 ددع"},
		{"Kiln 2", DirRTL, "Kiln 2"},
		{"שלום Kiln", DirRTL, "Kiln םולש"},
	} {
		r := []rune(tc.logical)
		dir := tc.dir
		if dir == DirAuto {
			dir = ParagraphDirection(r)
		}
		if got := string(VisualOrder(r, BidiLevels(r, dir))); got != tc.visual {
			t.Errorf("%q (%s) -> %q, want %q", tc.logical, tc.dir, got, tc.visual)
		}
	}
	if d := ParagraphDirection([]rune("123 שלום")); d != DirRTL {
		t.Errorf("direction %s, want rtl", d)
	}
	if d := ParagraphDirection([]rune("123")); d != DirLTR {
		t.Errorf("direction %s, want ltr", d)
	}
}

func TestShapeArabic(t *testing.T) {
	for _, tc := range []struct {
		word string
		want []rune
	}{
		{"سلام", []rune{0xFEB3, 0xFEFC, 0xFEE1}},                  // seen initial, lam-alef final, meem isolated
		{"مرحبا", []rune{0xFEE3, 0xFEAE, 0xFEA3, 0xFE92, 0xFE8E}}, // reh does not join forward, so hah starts again
		{"بيت", []rune{0xFE91, 0xFEF4, 0xFE96}},
		{"كتاب", []rune{0xFEDB, 0xFE98, 0xFE8E, 0xFE8F}},
		{"لا", []rune{0xFEFB}},
		{"لأ", []rune{0xFEF7}},
		{"ء", []rune{0xFE80}},
		{"بَيت", []rune{0xFE91, 0x064E, 0xFEF4, 0xFE96}}, // a fatha is looked through
		{"ب ب", []rune{0xFE8F, ' ', 0xFE8F}},
		{"بـب", []rune{0xFE91, 0x0640, 0xFE90}}, // tatweel joins both sides
		{"Kiln", []rune("Kiln")},
	} {
		if got := ShapeArabic([]rune(tc.word)); !slices.Equal(got, tc.want) {
			t.Errorf("ShapeArabic(%q) = %s, want %s", tc.word, hexRunes(got), hexRunes(tc.want))
		}
	}
}

func hexRunes(rs []rune) string {
	var s []string
	for _, r := range rs {
		s = append(s, fmt.Sprintf("%04X", r))
	}
	return strings.Join(s, " ")
}

func TestMissingGlyphsReported(t *testing.T) {
	c := regularChain(t)
	tb := NewTable()
	tb.Set("ja", "title", "パン屋 Bakery")
	tb.Set("he", "title", "מאפייה")
	tb.Set("ru", "title", "Пекарня")
	b := Box{Name: "title", Key: "title", Size: [2]float64{8, 32}, Overflow: OverflowFail, LineSpacing: 1}
	_, rep, err := FitBox(c, tb, "ja", b, 200, 60)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"U+30D1 Katakana", "U+30F3 Katakana", "U+5C4B Han"}
	if rep.Status != StatusMissingGlyphs || !reflect.DeepEqual(rep.MissingGlyphs, want) || !rep.Failed() {
		t.Errorf("ja report = %+v, want missing %v", rep, want)
	}
	if _, rep, _ = FitBox(c, tb, "he", b, 200, 60); rep.Status != StatusMissingGlyphs || rep.Direction != DirRTL || !strings.HasSuffix(rep.MissingGlyphs[0], "Hebrew") {
		t.Errorf("he report = %+v", rep)
	}
	if _, rep, _ = FitBox(c, tb, "ru", b, 200, 60); rep.Status != StatusOK {
		t.Errorf("ru report = %+v", rep)
	}
	if _, rep, _ = FitBox(c, tb, "de", b, 200, 60); rep.Status != StatusMissingString || !rep.Failed() {
		t.Errorf("de report = %+v", rep)
	}
	// A fallback font is reached only for what the fonts before it lack.
	mono, err := ParseFont("go:mono", gomono.TTF)
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := NewChain(c.Fonts[0], mono)
	if g, ok := c2.lookup('A'); !ok || g.font != 0 {
		t.Errorf("'A' from font %d, want the primary", g.font)
	}
	if c2.Has('屋') {
		t.Error("no Go font has 屋")
	}
}

func TestBakeTextureDeterministic(t *testing.T) {
	c := regularChain(t)
	tb, err := ParseTable("s.csv", []byte("key,en,ru,el\nname,Bakery,Пекарня,Αρτοποιείο\nhours,Open daily from 8 to 18,Ежедневно с 8 до 18,Καθημερινά 8 έως 18\n"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := ParseRecipe([]byte(`version: 1
texture:
  width: 128
  height: 64
  background: '#203040'
  boxes:
    - {key: name, rect: [4, 4, 120, 28], size: [6, 30], align: center}
    - {key: hours, rect: [4, 36, 120, 24], size: [6, 12], maxLines: 2, color: '#ffd080'}
`))
	if err != nil {
		t.Fatal(err)
	}
	var prev *image.NRGBA
	for _, loc := range tb.Locales {
		a, reps, _, err := BakeTexture(c, tb, loc, rec.Texture, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _, _, _ := BakeTexture(c, tb, loc, rec.Texture, nil)
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("%s: two bakes differ", loc)
		}
		if prev != nil && bytes.Equal(a.Pix, prev.Pix) {
			t.Errorf("%s: same pixels as the previous locale", loc)
		}
		prev = a
		for _, r := range reps {
			if r.Status != StatusOK || r.Size < r.MinSize || r.Size > r.MaxSize {
				t.Errorf("%s/%s: %+v", loc, r.Name, r)
			}
		}
		// Text was drawn inside the first box and nothing outside the boxes.
		if a.NRGBAAt(2, 2) != (a.NRGBAAt(0, 0)) || a.NRGBAAt(0, 0).R != 0x20 {
			t.Errorf("%s: background changed outside the boxes", loc)
		}
		lit := 0
		for y := 4; y < 32; y++ {
			for x := 4; x < 124; x++ {
				if a.NRGBAAt(x, y).R > 0x80 {
					lit++
				}
			}
		}
		if lit < 50 {
			t.Errorf("%s: only %d text pixels in the name box", loc, lit)
		}
	}
}

func TestParseRecipeErrors(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"version: 2\n", "version"},
		{"version: 1\n", "exactly one"},
		{"version: 1\nsign: {text: {key: a}}\ntexture: {width: 1, height: 1}\n", "exactly one"},
		{"version: 1\nsign: {text: {key: a, rect: [0, 0, 1, 1]}}\n", "no rect"},
		{"version: 1\nsign: {text: {}}\n", "key is required"},
		{"version: 1\ntexture: {width: 8, height: 8, boxes: [{key: a}]}\n", "rect"},
		{"version: 1\ntexture: {width: 8, height: 8, boxes: [{key: a, rect: [0,0,4,4], size: [10, 5]}]}\n", "ascending"},
		{"version: 1\ntexture: {width: 8, height: 8, boxes: [{key: a, rect: [0,0,4,4], align: middle}]}\n", "align"},
		{"version: 1\ntexture: {width: 8, height: 8, boxes: [{key: a, rect: [0,0,4,4]}, {key: a, rect: [0,0,4,4]}]}\n", "repeats"},
		{"version: 1\nbogus: 1\n", "bogus"},
	} {
		if _, err := ParseRecipe([]byte(tc.src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ParseRecipe(%q) err = %v, want %q", tc.src, err, tc.want)
		}
	}
	if _, err := Format(); err != nil {
		t.Fatal(err)
	}
}
