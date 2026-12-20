package localize

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/l10n"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestManifestLocale(t *testing.T) {
	for in, want := range map[string]string{"en": "en", "pt_BR": "pt-BR", "zh_hans": "zh-Hans", "qps-ploc": "qps-Ploc"} {
		if got, err := ManifestLocale(in); err != nil || got != want {
			t.Errorf("ManifestLocale(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"sr@latin", "en.UTF-8", ""} {
		if got, err := ManifestLocale(in); err == nil {
			t.Errorf("ManifestLocale(%q) = %q, want an error", in, got)
		}
	}
}

func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanAssetDir(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root,
		"vo/en/intro.wav", "vo/ja/intro.wav", "vo/pt-BR/intro.wav",
		"vo/en/boss/taunt.wav", "vo/ja/boss/taunt.wav",
		"vo/act1/en/door.wav",
		"vo/readme.txt", "vo/fr/intro.wav", "vo/.cache/en/intro.wav", "vo/en/.DS_Store",
	)
	locales := map[string]string{"en": "en", "ja": "ja", "pt_BR": "pt-BR"}
	got, err := ScanAssetDir(root, filepath.Join(root, "vo"), locales)
	if err != nil {
		t.Fatal(err)
	}
	want := []AssetVariant{
		{"vo/act1/door.wav", "en", "vo/act1/en/door.wav"},
		{"vo/boss/taunt.wav", "en", "vo/en/boss/taunt.wav"},
		{"vo/boss/taunt.wav", "ja", "vo/ja/boss/taunt.wav"},
		{"vo/intro.wav", "en", "vo/en/intro.wav"},
		{"vo/intro.wav", "ja", "vo/ja/intro.wav"},
		{"vo/intro.wav", "pt-BR", "vo/pt-BR/intro.wav"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanAssetDir =\n%v\nwant\n%v", got, want)
	}

	// Two files that become the same asset and locale are refused.
	writeFiles(t, root, "vo/boss/ja/taunt.wav")
	if _, err := ScanAssetDir(root, filepath.Join(root, "vo"), locales); err == nil {
		t.Error("ScanAssetDir accepted two files for vo/boss/taunt.wav in ja")
	}
	if _, err := ScanAssetDir(filepath.Join(root, "vo"), root, locales); err == nil {
		t.Error("ScanAssetDir accepted a directory outside the root")
	}
}

const foreignManifest = `version: 1
base_locale: en
assets:
  sfx/click.wav:
    en: sfx/click.wav
  shop.png:
    en: en/shop.png
    fr: fr/shop.png
  vo/cut.wav:
    en: vo/en/cut.wav
groups:
  shared:
    - sfx/click.wav
  vo:
    - vo/cut.wav
`

func TestMergeAssetManifest(t *testing.T) {
	old, err := l10n.ParseAssetManifest([]byte(foreignManifest))
	if err != nil {
		t.Fatal(err)
	}
	// fr/shop.png is a hand-made variant that still exists; vo/en/cut.wav was deleted.
	exists := map[string]bool{"fr/shop.png": true}
	u := AssetUpdate{
		Variants: []AssetVariant{
			{"shop.png", "en", "en/shop.png"}, {"shop.png", "ja", "ja/shop.png"},
			{"vo/intro.wav", "en", "vo/en/intro.wav"}, {"vo/intro.wav", "ja", "vo/ja/intro.wav"},
			{"vo/menu.wav", "en", "vo/en/menu.wav"},
			{"vo/bonus.wav", "ja", "vo/ja/bonus.wav"},
		},
		Groups: map[string][]string{"shop": {"shop.png", "shop.png"}, "vo": {"vo/intro.wav", "vo/menu.wav", "vo/bonus.wav"}},
		Owned:  []string{"en", "ja", "vo"},
		Exists: func(p string) bool { return exists[p] },
	}
	m, rep, err := MergeAssetManifest(old, u, []string{"en", "ja"})
	if err != nil {
		t.Fatal(err)
	}
	if old.Assets["vo/cut.wav"] == nil || len(old.Assets["shop.png"]) != 2 {
		t.Error("MergeAssetManifest modified the old manifest")
	}
	data, err := l10n.EncodeAssetManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	want := `version: 1
base_locale: en
assets:
  sfx/click.wav:
    en: sfx/click.wav
  shop.png:
    en: en/shop.png
    fr: fr/shop.png
    ja: ja/shop.png
  vo/bonus.wav:
    ja: vo/ja/bonus.wav
  vo/intro.wav:
    en: vo/en/intro.wav
    ja: vo/ja/intro.wav
  vo/menu.wav:
    en: vo/en/menu.wav
groups:
  shared:
    - sfx/click.wav
  shop:
    - shop.png
  vo:
    - vo/bonus.wav
    - vo/intro.wav
    - vo/menu.wav
`
	if string(data) != want {
		t.Errorf("merged manifest =\n%s\nwant\n%s", data, want)
	}

	// The written manifest survives NSGo Game's strict parser byte for byte.
	back, err := l10n.ParseAssetManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := l10n.EncodeAssetManifest(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("round trip changed the manifest: %v\n%s", err, again)
	}

	// The runtime resolves each locale's variant, falling back to the base locale along the BCP-47 chain.
	cat := l10n.NewAssetCatalog("")
	if err := cat.LoadAssetManifestYAML(data); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, locale, path, resolved string
		fallback                     bool
	}{
		{"vo/intro.wav", "ja", "vo/ja/intro.wav", "ja", false},
		{"vo/intro.wav", "ja-JP", "vo/ja/intro.wav", "ja", true},
		{"vo/menu.wav", "ja", "vo/en/menu.wav", "en", true},
		{"shop.png", "fr-CA", "fr/shop.png", "fr", true},
		{"sfx/click.wav", "ja", "sfx/click.wav", "en", true},
	} {
		got, ok := cat.Resolve(c.name, c.locale)
		if !ok || got.Path != c.path || got.ResolvedLocale != c.resolved || got.IsFallback != c.fallback {
			t.Errorf("Resolve(%s, %s) = %+v, %v", c.name, c.locale, got, ok)
		}
	}
	if _, ok := cat.Resolve("vo/bonus.wav", "en"); ok {
		t.Error("vo/bonus.wav resolved for en without an en or base variant")
	}
	if got := cat.AffectedGroups("en", "ja"); !slices.Equal(got, []string{"shop", "vo"}) {
		t.Errorf("AffectedGroups(en, ja) = %v", got)
	}

	if rep.BaseLocale != "en" || rep.Assets != 5 || rep.Kept != 1 || !slices.Equal(rep.Dropped, []string{"vo/cut.wav"}) {
		t.Errorf("report = %+v", rep)
	}
	if !slices.Equal(rep.Updated, []string{"shop.png", "vo/bonus.wav", "vo/intro.wav", "vo/menu.wav"}) || !slices.Equal(rep.Groups, []string{"shared", "shop", "vo"}) {
		t.Errorf("report updated %v groups %v", rep.Updated, rep.Groups)
	}
	if !reflect.DeepEqual(rep.Missing, []AssetFinding{{"vo/menu.wav", []string{"ja"}}}) || !reflect.DeepEqual(rep.Orphans, []AssetFinding{{"vo/bonus.wav", []string{"ja"}}}) {
		t.Errorf("missing %+v orphans %+v", rep.Missing, rep.Orphans)
	}
	rep.Path = "assets.yaml"
	var codes []string
	for _, d := range rep.Diagnostics() {
		codes = append(codes, d.Severity+" "+d.Code+" "+d.Field)
		if d.File != "assets.yaml" || d.Message == "" || d.Fix == "" {
			t.Errorf("diagnostic %+v", d)
		}
	}
	if wantCodes := []string{diag.Warning + " " + diag.CodeLocalizeAssetMissing + " assets.vo/menu.wav", diag.Info + " " + diag.CodeLocalizeAssetOrphan + " assets.vo/bonus.wav"}; !slices.Equal(codes, wantCodes) {
		t.Errorf("diagnostics %q, want %q", codes, wantCodes)
	}

	// The same update in another order, merged again into its own output, writes the same bytes.
	slices.Reverse(u.Variants)
	m2, _, err := MergeAssetManifest(back, u, []string{"en", "ja"})
	if err != nil {
		t.Fatal(err)
	}
	if data2, _ := l10n.EncodeAssetManifest(m2); !bytes.Equal(data2, data) {
		t.Errorf("merging again changed the manifest:\n%s", data2)
	}
}

func TestMergeAssetManifestNew(t *testing.T) {
	m, rep, err := MergeAssetManifest(nil, AssetUpdate{Base: "en", Variants: []AssetVariant{{"a.png", "en", "en/a.png"}}}, []string{"en"})
	if err != nil || m.BaseLocale != "en" || m.Groups != nil || rep.Kept != 0 || rep.Missing != nil || rep.Orphans != nil {
		t.Fatalf("new manifest = %+v, %+v, %v", m, rep, err)
	}
	if _, _, err := MergeAssetManifest(nil, AssetUpdate{Variants: []AssetVariant{{"../a.png", "en", "a.png"}}}, nil); err == nil {
		t.Error("an asset name outside the root passed validation")
	}
}
