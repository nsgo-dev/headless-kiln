package localize

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// keptRuns returns the runs SplitPlaceholders keeps.
func keptRuns(s string) []string {
	var out []string
	for _, sg := range SplitPlaceholders(s) {
		if sg.Keep {
			out = append(out, sg.Text)
		}
	}
	return out
}

// visible drops the bidi format characters the rtl mode adds.
func visible(s string) string {
	return strings.Map(func(r rune) rune {
		if invisible(r) {
			return -1
		}
		return r
	}, s)
}

func TestPseudoKeepsPlaceholders(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		keep     []string
	}{
		{"printf", "Hello %s, %d items at %.2f (100%%) %-5d %x", []string{"%s", "%d", "%.2f", "%%", "%-5d", "%x"}},
		{"printf positional", "%1$s of %2$d, %[1]d, %(name)s and %@", []string{"%1$s", "%2$d", "%[1]d", "%(name)s", "%@"}},
		{"percent sign", "50% off", nil},
		{"format", "Hi {0}, {name} has {1:N2} of {count, number}", []string{"{0}", "{name}", "{1:N2}", "{count, number}"}},
		{"icu plural", "{count, plural, =0 {no items} one {# item} other {# items}} left", []string{"{count, plural, =0 {", "} one {#", "} other {#", "}}"}},
		{"icu select nested", "{g, select, female {She has {n} cats} other {They have {n} cats}}", []string{"{g, select, female {", "{n}", "} other {", "{n}", "}}"}},
		{"markup", `<b>Bold</b> and <a href="x">a link</a><br/><!-- note -->`, []string{"<b>", "</b>", `<a href="x">`, "</a><br/><!-- note -->"}},
		{"escapes", `Line\nNext\t\u00e9 \\ \"q\"`, []string{`\n`, `\t\u00e9`, `\\`, `\"`, `\"`}},
		{"references", "Tom &amp; Jerry &#39;s &#x41;", []string{"&amp;", "&#39;", "&#x41;"}},
		{"templates", "${user} has {{count}} new", []string{"${user}", "{{count}}"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := keptRuns(tc.in); !reflect.DeepEqual(got, tc.keep) {
				t.Fatalf("kept %q, want %q", got, tc.keep)
			}
			for _, mode := range PseudoModes {
				out := Pseudo{Mode: mode, Expand: DefaultPseudoExpand}.String(tc.in)
				// Every kept run is in the output, byte for byte and in order.
				rest := out
				for _, k := range tc.keep {
					i := strings.Index(rest, k)
					if i < 0 {
						t.Fatalf("%s: %q lost %q", mode, out, k)
					}
					rest = rest[i+len(k):]
				}
				// Outside them, no letter that has a look-alike is left.
				text := out
				for _, k := range tc.keep {
					text = strings.Replace(text, k, "", 1)
				}
				for _, r := range text {
					if _, ok := accents[r]; ok {
						t.Errorf("%s: %q keeps %q unaccented", mode, out, r)
						break
					}
				}
			}
		})
	}
}

func TestPseudoAccentsAreInTheGoFonts(t *testing.T) {
	c := regularChain(t)
	for from, to := range accents {
		if !c.Has(to) {
			t.Errorf("%q -> %q: not in Go Regular", from, to)
		}
	}
}

func TestPseudoExpansionAndBrackets(t *testing.T) {
	word := "abcdefghij"
	for _, n := range []int{1, 4, 10, 15, 25, 40, 60, 100, 300} {
		src := strings.Repeat(word, n/10+1)[:n]
		for _, expand := range []float64{0, 0.3, DefaultPseudoExpand, 0.5} {
			out := Pseudo{Mode: PseudoAccented, Expand: expand}.String(src)
			if !strings.HasPrefix(out, "[") || !strings.HasSuffix(out, "]") {
				t.Fatalf("%q not bracketed", out)
			}
			grown := utf8.RuneCountInString(out) - 2 - n
			want := expand * pseudoScale(n) * float64(n)
			if d := float64(grown) - want; d < -0.5-1e-9 || d > 0.5+1e-9 {
				t.Errorf("n %d expand %g: grew %d runes, want %.1f", n, expand, grown, want)
			}
			// The ratio stays within the guidance: up to 3 times expand for short strings, expand itself for long ones.
			if ratio := float64(grown) / float64(n); n > 70 && (ratio < expand-0.01 || ratio > expand+0.01) || ratio > 3*expand+0.5/float64(n)+1e-9 {
				t.Errorf("n %d expand %g: ratio %.3f", n, expand, ratio)
			}
		}
	}
	if got := (Pseudo{Mode: PseudoAccented}).String("Open"); got != "[Öpéñ]" {
		t.Errorf("no expansion: %q", got)
	}
	if got := (Pseudo{Mode: PseudoAccented, Expand: DefaultPseudoExpand}).String("Open"); !strings.HasPrefix(got, "[Öpéñ ļ") || utf8.RuneCountInString(got) != 2+4+4 {
		t.Errorf("padded: %q", got)
	}
}

func TestPseudoDeterministic(t *testing.T) {
	tbl := NewTable()
	for i, s := range []string{"Bakery", "Open every day from eight in the morning", "{n, plural, one {# loaf} other {# loaves}}"} {
		tbl.Set("en", string(rune('a'+i)), s)
	}
	for _, mode := range PseudoModes {
		p := Pseudo{Mode: mode, Expand: DefaultPseudoExpand}
		var first []byte
		for range 3 {
			pt := p.Table(tbl, "en", PseudoLocale(mode))
			tbl2 := NewTable()
			tbl2.Merge(tbl)
			tbl2.Merge(pt)
			data, err := MarshalTable("x.csv", tbl2, "en", PseudoLocale(mode))
			if err != nil {
				t.Fatal(err)
			}
			if first == nil {
				first = data
			} else if !bytes.Equal(first, data) {
				t.Fatalf("%s: output differs between runs", mode)
			}
		}
	}
}

func TestPseudoTableRoundTrip(t *testing.T) {
	src := NewTable()
	for _, kv := range [][2]string{
		{"shop.name", "Bakery"},
		{"Open", "Open"}, // a gettext-style key that is its own source text
		{"shop.hours", "Open 8-18, \"daily\"\nClosed on Sundays"},
		{"greet", "Hi {name}, <b>%d</b> new &amp; \\n unread"},
		{"tab", "a\tb"},
	} {
		src.Set("en", kv[0], kv[1])
	}
	src.Keys = append(src.Keys, "untranslated") // a key without source text stays missing
	for _, mode := range PseudoModes {
		loc := PseudoLocale(mode)
		pt := Pseudo{Mode: mode, Expand: DefaultPseudoExpand}.Table(src, "en", loc)
		all := NewTable()
		all.Merge(src)
		all.Merge(pt)
		for _, name := range []string{"t.csv", "t.po", "t.xlf", "t.xliff"} {
			data, err := MarshalTable(name, all, "en", loc)
			if err != nil {
				t.Fatal(err)
			}
			back, err := ParseTable(name, data)
			if err != nil {
				t.Fatalf("%s %s: %v\n%s", mode, name, err, data)
			}
			if !reflect.DeepEqual(back.Keys, all.Keys) {
				t.Errorf("%s %s: keys %q, want %q", mode, name, back.Keys, all.Keys)
			}
			if !reflect.DeepEqual(back.Strings[loc], pt.Strings[loc]) {
				t.Errorf("%s %s: pseudo strings\n%q\nwant\n%q", mode, name, back.Strings[loc], pt.Strings[loc])
			}
			if name != "t.po" && !reflect.DeepEqual(back.Strings["en"], src.Strings["en"]) {
				t.Errorf("%s %s: source strings %q", mode, name, back.Strings["en"])
			}
			if _, ok := back.Lookup(loc, "untranslated"); ok {
				t.Errorf("%s %s: untranslated key has a string", mode, name)
			}
		}
	}
}

func TestPseudoRTL(t *testing.T) {
	p := Pseudo{Mode: PseudoRTL}
	out := p.String("ab {0} cd")
	want := "\u200F[\u200F\u202Eåb\u202C\u200F {0} \u200F\u202Eçď\u202C\u200F]"
	if out != want {
		t.Fatalf("%+q, want %+q", out, want)
	}
	r := []rune(out)
	if d := ParagraphDirection(r); d != DirRTL {
		t.Errorf("direction %s, want rtl", d)
	}
	// Each word reads backwards, the placeholder forwards, and the words run right to left.
	if got := visible(string(VisualOrder(r, BidiLevels(r, DirRTL)))); got != "[ďç {0} bå]" {
		t.Errorf("visual %q", got)
	}
	// A placeholder that starts the string does not set the paragraph left to right.
	if d := ParagraphDirection([]rune(p.String("%s files"))); d != DirRTL {
		t.Errorf("direction %s, want rtl", d)
	}
	// The layout lays it out right to left, aligned to the right at align start.
	fit, err := Layout(regularChain(t), out, Style{Width: 200, Height: 40, MinSize: 12, MaxSize: 12, Align: AlignStart, VAlign: VAlignMiddle, Direction: DirAuto, LineSpacing: 1})
	if err != nil {
		t.Fatal(err)
	}
	if fit.Direction != DirRTL || len(fit.Missing) != 0 || fit.Glyphs[0].X < 100 {
		t.Errorf("layout: dir %s missing %v first glyph at %g", fit.Direction, fit.Missing, fit.Glyphs[0].X)
	}
}

func TestBidiOverridesAndMarks(t *testing.T) {
	for _, tc := range []struct{ logical, dir, visual string }{
		{"a\u202Ebc\u202Cd", DirLTR, "acbd"},
		{"\u200Fabc def", DirAuto, "abc def"},
		{"\u200F\u202Eabc\u202C\u200F \u200F\u202Edef\u202C\u200F", DirAuto, "fed cba"},
		{"שלום \u202Dab\u202C", DirRTL, "ab םולש"},
		{"\u200F12", DirRTL, "12"},
	} {
		r := []rune(tc.logical)
		dir := tc.dir
		if dir == DirAuto {
			dir = ParagraphDirection(r)
		}
		if got := visible(string(VisualOrder(r, BidiLevels(r, dir)))); got != tc.visual {
			t.Errorf("%+q (%s) -> %q, want %q", tc.logical, tc.dir, got, tc.visual)
		}
	}
	if d := ParagraphDirection([]rune("\u200Eשלום")); d != DirLTR {
		t.Errorf("LRM direction %s", d)
	}
}
