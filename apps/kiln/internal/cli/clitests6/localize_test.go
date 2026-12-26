package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetbuild"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"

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

	// -a11y measures the sign's one text run against the sign face and its drop shadow.
	_, doc, stderr = runLocalize(t, recipe, "-o", filepath.Join(dir, "a11y"), "-a11y")
	for _, l := range doc.Locales {
		if len(l.A11y) != 1 || l.A11y[0].Box != "text" || l.A11y[0].Contrast < 1 || len(l.A11y[0].CVD) != 3 || l.A11y[0].XHeight <= 0 {
			t.Errorf("%s a11y: %+v (%s)", l.Locale, l.A11y, stderr)
		}
	}
}

func TestCLILocalizeA11y(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shop.csv"), []byte("key,en,de\nshop.name,Bakery,Bäckerei\nshop.hours,Open daily,Täglich offen\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recipe := filepath.Join(dir, "shop.localize.yaml")
	// The title is dark on a light panel; the hours are grey on white, 4.47:1, and their 12 px em leaves a 6.4 px x-height.
	if err := os.WriteFile(recipe, []byte(`version: 1
strings: [shop.csv]
texture:
  width: 160
  height: 64
  background: '#ffffff'
  boxes:
    - {name: title, key: shop.name, rect: [4, 4, 152, 32], size: [20, 20], color: '#1a1a1a'}
    - {name: hours, key: shop.hours, rect: [4, 40, 152, 20], size: [12, 12], color: '#777777'}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	code, doc, stderr := runLocalize(t, recipe, "-o", out)
	if code != clicore.ExitOK || len(doc.Locales[0].A11y) != 0 {
		t.Fatalf("without -a11y: exit %d %s %+v", code, stderr, doc.Locales)
	}

	code, doc, _ = runLocalize(t, recipe, "-o", out, "-a11y", "-a11y-heatmap")
	if code != clicore.ExitFailed || doc.OK {
		t.Fatalf("-a11y: exit %d ok %v", code, doc.OK)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Code+" "+d.Field)
		if d.Severity != diag.Error || d.File != recipe || !strings.Contains(d.Message, "/shop.png: run hours: ") {
			t.Errorf("diagnostic %+v", d)
		}
	}
	want := []string{
		diag.CodeLocalizeLowContrast + " hours", diag.CodeLocalizeTextTooSmall + " hours",
		diag.CodeLocalizeLowContrast + " hours", diag.CodeLocalizeTextTooSmall + " hours",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("diagnostics %q, want %q", got, want)
	}
	for _, l := range doc.Locales {
		if l.OK || len(l.A11y) != 2 || l.A11y[0].LowContrast || l.A11y[0].TooSmall || !l.A11y[1].LowContrast || l.A11y[1].Contrast != 4.47 || l.A11yHeatmap != l.Locale+"/shop.a11y.png" {
			t.Errorf("%s: %+v", l.Locale, l)
		}
		if _, err := os.Stat(filepath.Join(out, l.A11yHeatmap)); err != nil {
			t.Error(err)
		}
	}

	// Seen at twice the size, the hours are big enough, and at a 24 px em they are large text, which needs only 3:1.
	code, doc, _ = runLocalize(t, recipe, "-o", out, "-a11y", "-a11y-scale", "2", "-locales", "de")
	if code != clicore.ExitOK || len(doc.Diagnostics) != 0 || !doc.Locales[0].A11y[1].Large {
		t.Errorf("scale 2: exit %d %+v", code, doc.Diagnostics)
	}
	// A lower minimum passes the size check too.
	_, doc, _ = runLocalize(t, recipe, "-o", out, "-a11y", "-a11y-min-px", "6", "-locales", "de")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLocalizeLowContrast {
		t.Errorf("min 6px: %+v", doc.Diagnostics)
	}

	// -report junit names each finding's rule.
	var stdout, stderrBuf bytes.Buffer
	code = cliassetgraph.Run([]string{"localize", recipe, "-o", out, "-a11y", "-locales", "en", "-report", "junit"}, nil, &stdout, &stderrBuf)
	if code != clicore.ExitFailed || !strings.Contains(stdout.String(), `name="localize-low-contrast"`) || !strings.Contains(stdout.String(), `name="localize-text-too-small"`) || !strings.Contains(stderrBuf.String(), "a11y hours: contrast 4.47:1") {
		t.Errorf("junit: exit %d\n%s\nstderr: %s", code, stdout.String(), stderrBuf.String())
	}

	for _, args := range [][]string{
		{"-a11y-scale", "2"},
		{"-a11y-heatmap"},
		{"-a11y", "-a11y-scale", "0"},
		{"-a11y", "-a11y-min-px", "-1"},
		{"-report", "xml"},
	} {
		var o, e bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"localize", recipe, "-o", out}, args...), nil, &o, &e); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage: %s", args, code, e.String())
		}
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

func TestCLILocalizeAssetManifest(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"shop.csv": localizeStrings,
		"shop.localize.yaml": `version: 1
strings: [shop.csv]
locales: [en, ru]
texture:
  width: 96
  height: 32
  background: '#203040'
  boxes:
    - {name: title, key: shop.name, rect: [2, 2, 92, 28], size: [6, 20], align: center}
`,
		"vo/en/intro.wav": "en", "vo/ru/intro.wav": "ru", "vo/en/menu.wav": "en", "vo/ru/bonus.wav": "ru",
		// A hand-written manifest: Kiln keeps its click sound and group.
		"assets.yaml": "version: 1\nbase_locale: en\nassets:\n  sfx/click.wav:\n    en: sfx/click.wav\ngroups:\n  shared:\n    - sfx/click.wav\n",
	}
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recipe, out, manifest := filepath.Join(dir, "shop.localize.yaml"), filepath.Join(dir, "loc"), filepath.Join(dir, "assets.yaml")
	code, doc, stderr := runLocalize(t, recipe, "-o", out, "-manifest="+manifest, "-manifest-dir", filepath.Join(dir, "vo"))
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.Diagnostics)
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	want := `version: 1
base_locale: en
assets:
  loc/shop.png:
    en: loc/en/shop.png
    ru: loc/ru/shop.png
  sfx/click.wav:
    en: sfx/click.wav
  vo/bonus.wav:
    ru: vo/ru/bonus.wav
  vo/intro.wav:
    en: vo/en/intro.wav
    ru: vo/ru/intro.wav
  vo/menu.wav:
    en: vo/en/menu.wav
groups:
  shared:
    - sfx/click.wav
  shop:
    - loc/shop.png
  vo:
    - vo/bonus.wav
    - vo/intro.wav
    - vo/menu.wav
`
	if string(data) != want {
		t.Errorf("asset manifest =\n%s\nwant\n%s", data, want)
	}
	r := doc.AssetManifest
	if r == nil || r.Path != manifest || r.BaseLocale != "en" || !reflect.DeepEqual(r.Locales, []string{"en", "ru"}) || r.Assets != 5 || r.Kept != 1 || len(r.Updated) != 4 {
		t.Fatalf("assetManifest = %+v", r)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Severity+" "+d.Code+" "+d.Field)
		if d.File != manifest {
			t.Errorf("diagnostic file %q", d.File)
		}
	}
	if wantDiags := []string{diag.Warning + " " + diag.CodeLocalizeAssetMissing + " assets.vo/menu.wav", diag.Info + " " + diag.CodeLocalizeAssetOrphan + " assets.vo/bonus.wav"}; !reflect.DeepEqual(got, wantDiags) {
		t.Errorf("diagnostics %q, want %q", got, wantDiags)
	}

	// NSGo Game loads the manifest and reads each locale's file from the root, falling back to the base locale.
	cat := l10n.NewAssetCatalog("")
	if err := cat.LoadAssetManifestYAML(data); err != nil {
		t.Fatal(err)
	}
	fsys := os.DirFS(dir)
	png, res, err := cat.Read(fsys, "loc/shop.png", "ru-RU")
	if err != nil || res.ResolvedLocale != "ru" || !res.IsFallback || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("Read(loc/shop.png, ru-RU) = %+v, %v", res, err)
	}
	if wav, res, err := cat.Read(fsys, "vo/menu.wav", "ru"); err != nil || res.ResolvedLocale != "en" || string(wav) != "en" {
		t.Errorf("Read(vo/menu.wav, ru) = %+v, %v", res, err)
	}

	// A rerun writes the same bytes, and a deleted voice line leaves the manifest.
	if err := os.Remove(filepath.Join(dir, "vo", "ru", "bonus.wav")); err != nil {
		t.Fatal(err)
	}
	_, doc, _ = runLocalize(t, recipe, "-o", out, "-manifest="+manifest, "-manifest-dir", filepath.Join(dir, "vo"))
	again, _ := os.ReadFile(manifest)
	if wantAgain := strings.Replace(strings.Replace(want, "  vo/bonus.wav:\n    ru: vo/ru/bonus.wav\n", "", 1), "    - vo/bonus.wav\n", "", 1); string(again) != wantAgain {
		t.Errorf("rerun manifest =\n%s", again)
	}
	if r := doc.AssetManifest; r == nil || !reflect.DeepEqual(r.Dropped, []string{"vo/bonus.wav"}) || len(r.Orphans) != 0 {
		t.Errorf("rerun assetManifest = %+v", r)
	}
	_, _, _ = runLocalize(t, recipe, "-o", out, "-manifest="+manifest, "-manifest-dir", filepath.Join(dir, "vo"))
	if third, _ := os.ReadFile(manifest); !bytes.Equal(third, again) {
		t.Error("an unchanged rerun rewrote the manifest differently")
	}

	// -manifest alone writes assets.yaml in -o, relative to it; the pseudo locale stays out of it.
	code, doc, stderr = runLocalize(t, recipe, "-o", out, "-manifest", "-manifest-base", "ru", "-pseudo", "accented", "-locales", "en,ru")
	if code != clicore.ExitOK {
		t.Fatalf("-manifest alone: exit %d %s %+v", code, stderr, doc.Diagnostics)
	}
	local, err := os.ReadFile(filepath.Join(out, "assets.yaml"))
	if err != nil || string(local) != "version: 1\nbase_locale: ru\nassets:\n  shop.png:\n    en: en/shop.png\n    ru: ru/shop.png\ngroups:\n  shop:\n    - shop.png\n" {
		t.Errorf("default manifest = %q, %v", local, err)
	}

	for _, args := range [][]string{
		{"-manifest-dir", filepath.Join(dir, "vo")},
		{"-manifest-root", dir},
		{"-manifest", "-manifest-dir", filepath.Join(dir, "vo")}, // vo is outside the default root, -o
		{"-manifest", "-manifest-base", "sr@latin"},
		{"-manifest=" + recipe}, // not an asset manifest
	} {
		var o, e bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"localize", recipe, "-o", out}, args...), nil, &o, &e); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage: %s", args, code, e.String())
		}
	}
	var o, e bytes.Buffer
	if code := cliassetgraph.Run([]string{"localize", recipe, "-o", out, "-manifest", "-manifest-dir", filepath.Join(dir, "missing")}, nil, &o, &e); code != clicore.ExitFailed || !strings.Contains(e.String(), "-manifest-dir: ") {
		t.Errorf("missing -manifest-dir: exit %d, want failure: %s", code, e.String())
	}
}

func TestCLILocalizeFontSidecar(t *testing.T) {
	dir := t.TempDir()
	regular, _ := cadcore.TextFont("regular")
	files := map[string]string{
		"game.yaml": "version: 2\n",
		"l10n/shop.csv": "key,en,ja\n" +
			"shop.name,Bakery,パン屋\n" +
			"score,{n} points,{n} 点\n",
		"shop.localize.yaml": `version: 1
strings: [l10n/shop.csv]
locales: [en]
texture:
  width: 96
  height: 32
  background: '#203040'
  boxes:
    - {name: title, key: shop.name, rect: [2, 2, 92, 28], size: [6, 20], align: center}
`,
		"fonts/ui.ttf": string(regular),
		// A hand-written sidecar: its credit, size and chars survive.
		"fonts/ui.ttf.import.yaml": "version: 1\nfont:\n  size: 24\n  chars: ★\ncredit:\n  author: The Go Authors\n  license: BSD-3-Clause\n",
	}
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	recipe, out, font := filepath.Join(dir, "shop.localize.yaml"), filepath.Join(dir, "loc"), filepath.Join(dir, "fonts", "ui.ttf")
	// distinct sorts the runes of s by code point, each once.
	distinct := func(s string) string {
		rs := []rune(s)
		slices.Sort(rs)
		return string(slices.Compact(rs))
	}
	// collect is the character set NSGo Game's font target bakes from the sidecar Kiln wrote.
	collect := func() (*importsettings.File, string) {
		t.Helper()
		data, err := os.ReadFile(font + importsettings.Suffix)
		if err != nil {
			t.Fatal(err)
		}
		sf, err := importsettings.Parse(data)
		if err != nil {
			t.Fatalf("parse sidecar: %v\n%s", err, data)
		}
		if sf.Credit == nil || sf.Credit.Author != "The Go Authors" || sf.Font == nil || sf.Font.Chars != "★" || sf.Font.CharsFile != "fonts/ui.ttf"+cliuv.CharsFileSuffix || len(sf.Font.CharsFrom) != 0 {
			t.Fatalf("sidecar lost or misnamed keys:\n%s", data)
		}
		got, err := assetbuild.CollectFontChars(os.DirFS(dir), project.FontTarget{In: "fonts/ui.ttf", Out: "fonts/ui.fnt"}, sf.Font)
		if err != nil {
			t.Fatal(err)
		}
		return sf, got
	}

	code, doc, stderr := runLocalize(t, recipe, "-o", out, "-font-sidecar", font+"=en,ja")
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.Diagnostics)
	}
	sf, got := collect()
	if want := distinct("Bakery" + "パン屋" + " points" + " 点" + " 0123456789" + "★"); got != want {
		t.Errorf("NSGo Game collects %q, want %q", got, want)
	}
	if sf.Font.Size != 24 || sf.Font.Padding != nil {
		t.Errorf("font block = %+v", sf.Font)
	}
	if len(doc.FontSidecars) != 1 {
		t.Fatalf("fontSidecars = %+v", doc.FontSidecars)
	}
	r := doc.FontSidecars[0]
	if r.Font != font || r.Sidecar != font+importsettings.Suffix || r.CharsFile != "fonts/ui.ttf.chars.txt" || !reflect.DeepEqual(r.Locales, []string{"en", "ja"}) || r.Chars != len([]rune(got))-1 {
		t.Errorf("report = %+v", r)
	}
	// The Go font has no kana or Han: each is reported, and NSGo Game leaves it out at bake time.
	if want := []string{"U+30F3 Katakana", "U+30D1 Katakana", "U+5C4B Han", "U+70B9 Han"}; !reflect.DeepEqual(sorted(r.MissingGlyphs), sorted(want)) {
		t.Errorf("missing glyphs %q, want %q", r.MissingGlyphs, want)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLocalizeMissingGlyph || doc.Diagnostics[0].Severity != diag.Warning || doc.Diagnostics[0].File != font {
		t.Errorf("diagnostics = %+v", doc.Diagnostics)
	}
	first, _ := os.ReadFile(font + importsettings.Suffix)

	// Without locales the font draws the baked ones; -font-size and -font-padding replace the sidecar's, and -font-chars replaces the digits.
	code, doc, stderr = runLocalize(t, recipe, "-o", out, "-font-sidecar", font, "-font-size", "32", "-font-padding", "2", "-font-chars", "%")
	if code != clicore.ExitOK || len(doc.Diagnostics) != 0 {
		t.Fatalf("exit %d: %s %+v", code, stderr, doc.Diagnostics)
	}
	sf, got = collect()
	if want := distinct("Bakery" + " points" + "%" + "★"); got != want {
		t.Errorf("en only: NSGo Game collects %q, want %q", got, want)
	}
	if sf.Font.Size != 32 || sf.Font.Padding == nil || *sf.Font.Padding != 2 {
		t.Errorf("font block = %+v", sf.Font)
	}
	if again, _ := os.ReadFile(font + importsettings.Suffix); bytes.Equal(again, first) {
		t.Error("the second run left the sidecar unchanged")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-font-size", "20"}, "-font-size need -font-sidecar"},
		{[]string{"-font-sidecar", filepath.Join(dir, "l10n", "shop.csv")}, "must be a .ttf or .otf font"},
		{[]string{"-font-sidecar", font + "="}, "names no locale"},
		{[]string{"-font-sidecar", font, "-font-sidecar", font}, "twice"},
		{[]string{"-font-sidecar", font + "=fr"}, `locale "fr" is in no string table`},
		{[]string{"-font-sidecar", font, "-font-size", "5000"}, "-font-size must lie in"},
		{[]string{"-font-sidecar", font, "-font-padding", "-1"}, "-font-padding must lie in"},
		{[]string{"-font-sidecar", font, "-font-chars", "a\tb"}, "-font-chars may not hold control characters"},
	} {
		var o, e bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"localize", recipe, "-o", out}, tc.args...), nil, &o, &e); code != clicore.ExitUsage || !strings.Contains(e.String(), tc.want) {
			t.Errorf("%v: exit %d %q, want usage %q", tc.args, code, e.String(), tc.want)
		}
	}
	var o, e bytes.Buffer
	if code := cliassetgraph.Run([]string{"localize", recipe, "-o", out, "-font-sidecar", filepath.Join(dir, "fonts", "none.otf")}, nil, &o, &e); code != clicore.ExitFailed || !strings.Contains(e.String(), "-font-sidecar: ") {
		t.Errorf("missing -font-sidecar: exit %d %q, want failure", code, e.String())
	}
}

// sorted returns a sorted copy of s.
func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}
