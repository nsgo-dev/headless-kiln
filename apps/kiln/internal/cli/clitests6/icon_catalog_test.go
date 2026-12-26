package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/inventory"
)

const iconCatalogYAML = `# Items of the test game.
version: 2
items:
  - id: sword
    name: Sword
    icon: asset:ui/items/sword.png
  - id: shield
    name: Shield # mapped in models.yaml
    maxStack: 1
  - id: potion
    name: Potion
    maxStack: 20
  - id: bow
    icon: https://cdn.example/bow.png
  - id: blade
    icon: asset:ui/items/sword.png
`

// writeIconCatalog lays out a game directory: the catalog, models/ holding sword and bow, a round shield in gear/ that models.yaml maps to shield and to blade's shared icon, and no potion model.
func writeIconCatalog(t *testing.T, dir string) (catalog, models, modelMap string) {
	t.Helper()
	models = filepath.Join(dir, "models")
	for _, m := range []struct{ kind, path string }{
		{"sword", filepath.Join(models, "sword.glb")},
		{"sword", filepath.Join(models, "bow.glb")},
		{"shield", filepath.Join(dir, "gear", "round-shield.glb")},
	} {
		if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", m.kind, "-o", m.path); code != clicore.ExitOK {
			t.Fatalf("weapon %s failed (%d): %s", m.kind, code, stderr)
		}
	}
	catalog = filepath.Join(dir, "items.yaml")
	modelMap = filepath.Join(dir, "models.yaml")
	if err := os.WriteFile(catalog, []byte(iconCatalogYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelMap, []byte("shield: gear/round-shield.glb\nblade: models/sword.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return catalog, models, modelMap
}

func runIconCatalog(t *testing.T, args ...string) clicore.IconCatalogResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"icon", "-size", "32", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("icon -catalog failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc clicore.IconCatalogResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	return doc
}

func TestIconCatalog(t *testing.T) {
	dir := t.TempDir()
	catalog, models, modelMap := writeIconCatalog(t, dir)
	outDir := filepath.Join(dir, "resources")
	rewritten := filepath.Join(dir, "items.out.yaml")

	doc := runIconCatalog(t, "-catalog", catalog, "-models", models, "-model-map", modelMap, "-out-dir", outDir, "-rewrite", rewritten)
	if !doc.OK || doc.Command != "icon" || doc.Device != "cpu" || doc.Catalog != catalog || doc.OutDir != outDir || doc.Size != 32 {
		t.Fatalf("unexpected document: %+v", doc)
	}
	want := []struct{ id, icon, model, shared string }{
		{"sword", "asset:ui/items/sword.png", filepath.Join(models, "sword.glb"), ""},
		{"shield", "asset:icons/shield.png", filepath.Join(dir, "gear", "round-shield.glb"), ""},
		{"bow", "asset:icons/bow.png", filepath.Join(models, "bow.glb"), ""},
		{"blade", "asset:ui/items/sword.png", filepath.Join(dir, "models", "sword.glb"), "sword"},
	}
	if len(doc.Items) != len(want) {
		t.Fatalf("items = %+v, want %d", doc.Items, len(want))
	}
	for i, w := range want {
		e := doc.Items[i]
		if e.ID != w.id || e.Icon != w.icon || e.Model != w.model || e.SharedWith != w.shared {
			t.Errorf("items[%d] = %+v, want %+v", i, e, w)
		}
		if wantOut := filepath.Join(outDir, filepath.FromSlash(strings.TrimPrefix(w.icon, "asset:"))); e.Output != wantOut {
			t.Errorf("items[%d].output = %q, want %q", i, e.Output, wantOut)
		}
		if w.shared != "" {
			continue
		}
		raw, err := os.ReadFile(e.Output)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode %s: %v", e.Output, err)
		}
		if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 || e.FillRatio <= 0 || e.PixelHash == "" {
			t.Errorf("items[%d]: %v icon, fill %v, hash %q", i, img.Bounds().Size(), e.FillRatio, e.PixelHash)
		}
	}
	if doc.Count != 3 || !slices.Equal(doc.Missing, []string{"potion"}) {
		t.Errorf("count %d, missing %v; want 3 and [potion]", doc.Count, doc.Missing)
	}

	var missing, uri []diag.Diagnostic
	for _, d := range doc.Diagnostics {
		switch d.Code {
		case diag.CodeIconModelMissing:
			missing = append(missing, d)
		case diag.CodeIconCatalogURI:
			uri = append(uri, d)
		}
	}
	if len(missing) != 1 || missing[0].Object != "potion" || missing[0].Severity != diag.Warning || missing[0].File != catalog || missing[0].Line != 10 {
		t.Errorf("icon-model-missing = %+v, want potion at line 10", missing)
	}
	if len(uri) != 1 || uri[0].Object != "bow" || uri[0].Field != "items[3].icon" || uri[0].Line != 14 {
		t.Errorf("icon-catalog-uri = %+v, want bow's icon at line 14", uri)
	}

	// The catalog mode renders as single-file kiln icon does with the same flags.
	single := filepath.Join(dir, "single.png")
	code, stdout, stderr := clitest1.RunCapture(t, "icon", "-size", "32", "-json", "-o", single, filepath.Join(models, "sword.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("single icon failed (%d): %s", code, stderr)
	}
	var one clicore.IconResult
	if err := json.Unmarshal([]byte(stdout), &one); err != nil {
		t.Fatal(err)
	}
	if one.PixelHash != doc.Items[0].PixelHash {
		t.Errorf("catalog sword hash %s, single-file %s", doc.Items[0].PixelHash, one.PixelHash)
	}

	// -rewrite sets only the empty icon of a baked item and keeps the rest of the document.
	data, err := os.ReadFile(rewritten)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Rewrite != rewritten || doc.Rewritten != 1 {
		t.Errorf("rewrite %q, rewritten %d; want %q and 1", doc.Rewrite, doc.Rewritten, rewritten)
	}
	if !strings.HasPrefix(string(data), "# Items of the test game.\n") || !strings.Contains(string(data), "# mapped in models.yaml") {
		t.Errorf("rewritten catalog lost its comments:\n%s", data)
	}
	cat, err := inventory.Parse(data)
	if err != nil {
		t.Fatalf("rewritten catalog: %v\n%s", err, data)
	}
	for id, icon := range map[string]string{"sword": "asset:ui/items/sword.png", "shield": "asset:icons/shield.png", "potion": "", "bow": "https://cdn.example/bow.png", "blade": "asset:ui/items/sword.png"} {
		if it, _ := cat.Item(id); it.Icon != icon {
			t.Errorf("rewritten %s icon = %q, want %q", id, it.Icon, icon)
		}
	}
	if it, _ := cat.Item("shield"); it.Name != "Shield" || it.MaxStack != 1 {
		t.Errorf("rewritten shield = %+v", it)
	}

	// A second run gives the same pixels.
	again := runIconCatalog(t, "-catalog", catalog, "-models", models, "-model-map", modelMap, "-out-dir", filepath.Join(dir, "again"))
	for i := range again.Items {
		if again.Items[i].PixelHash != doc.Items[i].PixelHash {
			t.Errorf("run 2 items[%d] hash %s, run 1 %s", i, again.Items[i].PixelHash, doc.Items[i].PixelHash)
		}
	}
	if again.Rewrite != "" {
		t.Errorf("rewrite without -rewrite: %q", again.Rewrite)
	}
}

func TestIconCatalogErrors(t *testing.T) {
	dir := t.TempDir()
	catalog := filepath.Join(dir, "items.yaml")
	if err := os.WriteFile(catalog, []byte("version: 2\nitems:\n  - id: a\n  - id: b\n    icon: asset:x.png\n  - id: c\n    icon: asset:x.png\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"b", "c"} {
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "sword", "-o", filepath.Join(dir, n+".glb")); code != clicore.ExitOK {
			t.Fatalf("weapon failed (%d): %s", code, stderr)
		}
	}
	badMap := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badMap, []byte("nope: b.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken.yaml")
	if err := os.WriteFile(broken, []byte("version: 2\nitems:\n  - id: a\n  - id: a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		want   int
		stderr string
	}{
		{"argument", []string{"icon", "-catalog", catalog, "a.glb"}, clicore.ExitUsage, "takes no argument"},
		{"o", []string{"icon", "-catalog", catalog, "-o", "a.png"}, clicore.ExitUsage, "-o cannot"},
		{"achievement", []string{"icon", "-catalog", catalog, "-achievement", "a.yaml"}, clicore.ExitUsage, "mutually exclusive"},
		{"models without catalog", []string{"icon", "-models", dir, "a.glb"}, clicore.ExitUsage, "-models needs -catalog"},
		{"rewrite without catalog", []string{"icon", "-rewrite", "x.yaml", "a.glb"}, clicore.ExitUsage, "-rewrite needs -catalog"},
		{"unknown map id", []string{"icon", "-catalog", catalog, "-model-map", badMap}, clicore.ExitUsage, `"nope" is not an item`},
		{"shared icon, two models", []string{"icon", "-size", "16", "-catalog", catalog, "-out-dir", filepath.Join(dir, "out")}, clicore.ExitUsage, `also item "b"'s`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if code, _, stderr := clitest1.RunCapture(t, tc.args...); code != tc.want || !strings.Contains(stderr, tc.stderr) {
				t.Errorf("exit %d, want %d with %q: %s", code, tc.want, tc.stderr, stderr)
			}
		})
	}

	code, stdout, _ := clitest1.RunCapture(t, "icon", "-json", "-catalog", broken)
	var doc clicore.IconCatalogResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if code != clicore.ExitFailed || doc.OK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].File != broken || doc.Diagnostics[0].Line != 4 {
		t.Errorf("broken catalog: exit %d, %+v", code, doc)
	}
}
