package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
)

const localizeStrings = "key,en,ru,el,ja\n" +
	"shop.name,Bakery,Пекарня,Αρτοποιείο,パン屋\n" +
	"shop.hours,Open every day from eight in the morning,Ежедневно с восьми утра,Καθημερινά από τις οκτώ,毎日8時から\n"

func runLocalize(t *testing.T, args ...string) (int, cliuv.LocalizeResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"localize", "-json"}, args...), nil, &stdout, &stderr)
	var doc cliuv.LocalizeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\nstdout: %s\nstderr: %s", err, stdout.String(), stderr.String())
	}
	return code, doc, stderr.String()
}

func TestCLILocalizeTextureManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shop.csv"), []byte(localizeStrings), 0o644); err != nil {
		t.Fatal(err)
	}
	recipe := filepath.Join(dir, "shop.localize.yaml")
	if err := os.WriteFile(recipe, []byte(`version: 1
strings: [shop.csv]
locales: [en, ru, el]
texture:
  width: 128
  height: 64
  background: '#203040'
  boxes:
    - {name: title, key: shop.name, rect: [4, 4, 120, 28], size: [6, 30], align: center}
    - {name: hours, key: shop.hours, rect: [4, 36, 120, 24], size: [10, 12], maxLines: 1, overflow: warn}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	code, doc, stderr := runLocalize(t, recipe, "-o", out)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d ok %v: %s %+v", code, doc.OK, stderr, doc.Diagnostics)
	}
	data, err := os.ReadFile(filepath.Join(out, "localize.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m localize.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != 1 || m.Recipe != "shop.localize.yaml" || m.GOARCH != runtime.GOARCH || !reflect.DeepEqual(m.Fonts, []string{"go:regular"}) {
		t.Errorf("manifest header = %+v", m)
	}
	if !reflect.DeepEqual(m.Locales, doc.Locales) {
		t.Errorf("manifest locales differ from the JSON result")
	}
	var got []string
	for _, l := range m.Locales {
		got = append(got, l.Locale)
		if l.Texture != l.Locale+"/shop.png" || l.Model != "" || !l.OK || len(l.Boxes) != 2 {
			t.Errorf("%s: %+v", l.Locale, l)
			continue
		}
		if _, err := os.Stat(filepath.Join(out, l.Texture)); err != nil {
			t.Error(err)
		}
		title, hours := l.Boxes[0], l.Boxes[1]
		if title.Name != "title" || title.Status != localize.StatusOK || title.Size < 6 || title.Size > 30 || title.Lines != 1 {
			t.Errorf("%s title: %+v", l.Locale, title)
		}
		// Only the English hours are too long for one line at 10px, and that box only warns.
		wantStatus := localize.StatusOK
		if l.Locale == "en" {
			wantStatus = localize.StatusOverflow
		}
		if hours.Status != wantStatus || hours.OverflowRule != localize.OverflowWarn || hours.Size != 10 || hours.Lines < 1 {
			t.Errorf("%s hours: %+v", l.Locale, hours)
		}
	}
	if !reflect.DeepEqual(got, []string{"en", "ru", "el"}) {
		t.Errorf("locales = %v", got)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLocalizeOverflow || doc.Diagnostics[0].Severity != diag.Warning {
		t.Errorf("diagnostics = %+v", doc.Diagnostics)
	}

	// A second run writes the same bytes.
	first, _ := os.ReadFile(filepath.Join(out, "ru", "shop.png"))
	out2 := filepath.Join(dir, "out2")
	if code, _, _ := runLocalize(t, recipe, "-o", out2); code != clicore.ExitOK {
		t.Fatalf("second run exit %d", code)
	}
	second, _ := os.ReadFile(filepath.Join(out2, "ru", "shop.png"))
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Error("ru texture differs between runs")
	}

	// -overflow fail turns the same overflow into a failure, after writing everything.
	code, doc, _ = runLocalize(t, recipe, "-o", out2, "-overflow", "fail", "-locales", "en")
	if code != clicore.ExitFailed || doc.OK || len(doc.Locales) != 1 || doc.Locales[0].OK || doc.Diagnostics[0].Severity != diag.Error {
		t.Errorf("overflow fail: exit %d %+v", code, doc)
	}

	// Japanese has no glyphs in the Go fonts and no fallback was given.
	code, doc, _ = runLocalize(t, recipe, "-o", out2, "-locales", "ja")
	if code != clicore.ExitFailed || doc.Locales[0].Boxes[0].Status != localize.StatusMissingGlyphs {
		t.Fatalf("ja: exit %d %+v", code, doc)
	}
	if d := doc.Diagnostics[0]; d.Code != diag.CodeLocalizeMissingGlyph || !strings.Contains(d.Message, "U+30D1 Katakana") || !strings.Contains(d.Message, "-font-fallback") {
		t.Errorf("ja diagnostic = %+v", d)
	}

	if code, _, _ := runLocalize(t, recipe, "-o", out2, "-locales", "fr"); code != clicore.ExitUsage {
		t.Errorf("unknown locale exit %d, want usage", code)
	}
}

func TestCLILocalizeSign(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shop.csv"), []byte(localizeStrings), 0o644); err != nil {
		t.Fatal(err)
	}
	recipe := filepath.Join(dir, "inn.localize.yaml")
	if err := os.WriteFile(recipe, []byte(`version: 1
strings: [shop.csv]
locales: [en, ru]
sign:
  type: tavern-sign
  icon: shield
  text: {key: shop.name, size: [8, 40]}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	code, doc, stderr := runLocalize(t, recipe, "-o", out)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.Diagnostics)
	}
	for _, l := range doc.Locales {
		if l.Model != l.Locale+"/inn.glb" || l.Texture != l.Locale+"/inn.png" || l.Boxes[0].Status != localize.StatusOK || l.Boxes[0].Name != "text" {
			t.Errorf("%s: %+v", l.Locale, l)
		}
		glb, err := os.ReadFile(filepath.Join(out, l.Model))
		if err != nil || len(glb) < 128 || string(glb[:4]) != "glTF" {
			t.Errorf("%s: bad glb (%v)", l.Locale, err)
		}
	}
	en, _ := os.ReadFile(filepath.Join(out, "en", "inn.png"))
	ru, _ := os.ReadFile(filepath.Join(out, "ru", "inn.png"))
	if len(en) == 0 || bytes.Equal(en, ru) {
		t.Error("en and ru sign textures should both exist and differ")
	}
}

func TestCLILocalizeSpec(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"localize", "-spec"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, want := range []string{"*.localize.yaml", "fallback", "maxLines", "overflow"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("spec lacks %q", want)
		}
	}
}

func TestCLILocalizePseudo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shop.csv"), []byte(localizeStrings), 0o644); err != nil {
		t.Fatal(err)
	}
	po := "msgid \"\"\nmsgstr \"Language: en\\n\"\n\nmsgctxt \"shop.name\"\nmsgid \"Bakery\"\nmsgstr \"Bakery\"\n"
	if err := os.WriteFile(filepath.Join(dir, "en.po"), []byte(po), 0o644); err != nil {
		t.Fatal(err)
	}
	// "Bakery" fits on the one line the box allows at 10px; the pseudo text is more than twice as wide.
	for _, table := range []string{"shop.csv", "en.po"} {
		recipe := filepath.Join(dir, strings.TrimSuffix(table, filepath.Ext(table))+".localize.yaml")
		if err := os.WriteFile(recipe, []byte("version: 1\nstrings: ["+table+"]\ntexture:\n  width: 64\n  height: 24\n  boxes:\n    - {name: title, key: shop.name, rect: [4, 2, 52, 20], size: [10, 10], maxLines: 1}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, mode := range localize.PseudoModes {
			out := filepath.Join(dir, "out-"+table+"-"+mode)
			loc := localize.PseudoLocale(mode)
			code, doc, stderr := runLocalize(t, recipe, "-o", out, "-pseudo", mode, "-locales", "en")
			if code != clicore.ExitFailed || doc.OK || len(doc.Locales) != 2 {
				t.Fatalf("%s %s: exit %d ok %v: %s %+v", table, mode, code, doc.OK, stderr, doc.Locales)
			}
			en, ps := doc.Locales[0], doc.Locales[1]
			if en.Locale != "en" || !en.OK || en.Boxes[0].Status != localize.StatusOK || en.Pseudo != "" {
				t.Errorf("%s %s en: %+v", table, mode, en)
			}
			wantDir := localize.DirLTR
			if mode == localize.PseudoRTL {
				wantDir = localize.DirRTL
			}
			ext := filepath.Ext(table)
			if ps.Locale != loc || ps.OK || ps.Pseudo != mode || ps.PseudoFrom != "en" || ps.Strings != loc+ext || ps.Boxes[0].Status != localize.StatusOverflow || ps.Boxes[0].Direction != wantDir {
				t.Errorf("%s %s pseudo: %+v", table, mode, ps)
			}
			if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLocalizeOverflow || !strings.HasPrefix(doc.Diagnostics[0].Message, loc+": box title") {
				t.Errorf("%s %s diagnostics: %+v", table, mode, doc.Diagnostics)
			}
			data, err := os.ReadFile(filepath.Join(out, ps.Strings))
			if err != nil {
				t.Fatal(err)
			}
			written, err := localize.ParseTable(ps.Strings, data)
			if err != nil {
				t.Fatalf("%s %s: %v", table, mode, err)
			}
			if got, _ := written.Lookup(loc, "shop.name"); got != ps.Boxes[0].Text || !strings.Contains(got, "[") {
				t.Errorf("%s %s: written %q, baked %q", table, mode, got, ps.Boxes[0].Text)
			}
			if _, err := os.Stat(filepath.Join(out, loc, strings.TrimSuffix(filepath.Base(recipe), ".localize.yaml")+".png")); err != nil {
				t.Error(err)
			}

			// The written table can come back as input; its pseudo locale is derived again, and -overflow warn lets the check pass.
			code, doc, _ = runLocalize(t, recipe, "-o", out, "-pseudo", mode, "-strings", filepath.Join(out, ps.Strings), "-overflow", "warn")
			if code != clicore.ExitOK || len(doc.Locales) != 1 || doc.Locales[0].Boxes[0].Text != ps.Boxes[0].Text {
				t.Errorf("%s %s rerun: exit %d %+v", table, mode, code, doc.Locales)
			}
		}
	}

	recipe := filepath.Join(dir, "shop.localize.yaml")
	// Without padding, the bracketed accented label fits.
	if code, doc, _ := runLocalize(t, recipe, "-o", filepath.Join(dir, "tight"), "-pseudo", "accented", "-pseudo-expand", "0", "-pseudo-locale", "xx-pseudo"); code != clicore.ExitOK || doc.Locales[0].Locale != "xx-pseudo" || doc.Locales[0].Boxes[0].Text != "[Båķéŕý]" {
		t.Errorf("expand 0: exit %d %+v", code, doc.Locales)
	}
	for _, args := range [][]string{
		{"-pseudo", "mirror"},
		{"-pseudo-expand", "0.5"},
		{"-pseudo", "rtl", "-pseudo-expand", "-1"},
		{"-pseudo", "rtl", "-pseudo-from", "fr"},
		{"-pseudo", "rtl", "-pseudo-locale", "en"},
		{"-pseudo", "rtl", "-pseudo-locale", "a/b"},
	} {
		if code, _, _ := runLocalize(t, append([]string{recipe, "-o", filepath.Join(dir, "bad")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
