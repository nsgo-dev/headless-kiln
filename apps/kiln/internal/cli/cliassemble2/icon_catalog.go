package cliassemble2

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/inventory"
	"go.yaml.in/yaml/v3"
)

// catalogIconDir is where an item without an asset: icon gets its icon, relative to -out-dir.
const catalogIconDir = "icons"

// catalogModelSuffixes are the file names, after the item id, kiln icon -catalog looks for in -models, in the order it prefers them.
var catalogModelSuffixes = []string{".glb", ".gltf", ".obj", ".fbx", ".blend", ".vox", ".sculpt.yaml", ".cad.yaml", ".assembly.yaml", ".scene.yaml"}

// catalogFlags are the flags of kiln icon -catalog.
type catalogFlags struct {
	catalog  string
	models   string
	modelMap string
	rewrite  string
}

func defineCatalogFlags(fs *flag.FlagSet, f *catalogFlags) {
	fs.StringVar(&f.catalog, "catalog", "", "NSGo Game inventory item catalog `file`: bake one icon per item into -out-dir, the directory the game's asset: URIs name, at its icon's asset: path or icons/<id>.png")
	fs.StringVar(&f.models, "models", "", "`directory` of the catalog's models, each named <id>.glb, .gltf, .obj, .fbx, .blend, .vox, .sculpt.yaml, .cad.yaml, .assembly.yaml or .scene.yaml, the first found in that order (default the catalog's directory)")
	fs.StringVar(&f.modelMap, "model-map", "", "YAML `file` mapping item ids to model or scene paths, relative to the file, that replace -models' lookup for those items")
	fs.StringVar(&f.rewrite, "rewrite", "", "also write the catalog to a .yaml `file`, which may be the catalog itself, with each baked item's empty icon set to its asset: URI")
}

// checkUnused refuses the catalog flags without -catalog.
func (f catalogFlags) checkUnused(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "models", "model-map", "rewrite":
			err = clicore.Usagef("-%s needs -catalog", fl.Name)
		}
	})
	return err
}

// catalogBake renders the model at src as an icon written to dst with kiln icon's other flags.
type catalogBake func(src, dst string) (clicore.IconEntry, []diag.Diagnostic, error)

// catalogItemIcon is where one item's icon goes: its slash-separated path under -out-dir and the URI the catalog names it by; keep is true when the catalog already names an icon, so -rewrite leaves the item alone.
type catalogItemIcon struct {
	rel, uri string
	keep     bool
}

func (a *App) runCatalog(f catalogFlags, outDir string, c *clicore.Common, size int, rarity string, bake catalogBake) error {
	jsonOut := c.Json
	data, err := os.ReadFile(f.catalog)
	if err != nil {
		return err
	}
	doc := clicore.IconCatalogResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "icon", Diagnostics: []diag.Diagnostic{}},
		Catalog:    f.catalog,
		Size:       size,
		Rarity:     rarity,
		Items:      []clicore.IconCatalogEntry{},
		Missing:    []string{},
		GOARCH:     runtime.GOARCH,
	}
	finish := func() error {
		diag.Sort(doc.Diagnostics)
		if c.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		}
		return a.Finish(jsonOut, &doc, &doc.JSONResult)
	}
	cat, err := inventory.Parse(data)
	if err != nil {
		d, ok := diag.FromLoadErr(err, diag.StageParse)
		if !ok {
			return fmt.Errorf("%s: %w", f.catalog, err)
		}
		d.File = f.catalog
		doc.Diagnostics = append(doc.Diagnostics, d)
		return finish()
	}
	mapped, err := readModelMap(f.modelMap, cat)
	if err != nil {
		return err
	}
	modelsDir := f.models
	if modelsDir == "" {
		modelsDir = filepath.Dir(f.catalog)
	}
	if outDir == "" {
		stem := strings.TrimSuffix(filepath.Base(f.catalog), filepath.Ext(f.catalog))
		outDir = filepath.Join("out", strings.TrimSuffix(stem, ".items")+"-icons")
	}
	doc.OutDir = outDir

	// written maps an icon's path under outDir to the item and model that wrote it, so items sharing an icon share its model too.
	type writer struct{ id, model string }
	written := map[string]writer{}
	icons := map[string]string{}
	for i, item := range cat.Items() {
		at := fmt.Sprintf("%s: item %q", f.catalog, item.ID)
		icon, warn := catalogIconOf(item)
		if warn != "" {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeIconCatalogURI, Stage: diag.StageBuild, File: f.catalog, Field: fmt.Sprintf("items[%d].icon", i), Object: item.ID,
				Message: fmt.Sprintf("icon %q %s, so its icon is written to %s instead", item.Icon, warn, icon.rel),
				Fix:     "name the icon as an asset: path to a .png file inside the game's resources, or remove it so -rewrite sets it"}
			d.Locate(data)
			doc.Diagnostics = append(doc.Diagnostics, d)
		}
		if !filepath.IsLocal(filepath.FromSlash(icon.rel)) {
			return clicore.Usagef("%s: its icon path %s leaves -out-dir; give the item an asset: icon inside the game's resources", at, icon.rel)
		}
		model, ok := mapped[item.ID]
		if !ok {
			if model, err = findCatalogModel(modelsDir, item.ID); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
		}
		if model == "" {
			d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeIconModelMissing, Stage: diag.StageBuild, File: f.catalog, Field: fmt.Sprintf("items[%d]", i), Object: item.ID,
				Message: fmt.Sprintf("no model for item %q: %s holds no %s.glb or other model named after it and -model-map names none, so it gets no icon", item.ID, modelsDir, item.ID),
				Fix:     fmt.Sprintf("add %s to -models or map the item to its model in -model-map", item.ID+".glb")}
			d.Locate(data)
			doc.Diagnostics = append(doc.Diagnostics, d)
			doc.Missing = append(doc.Missing, item.ID)
			continue
		}
		dst := filepath.Join(outDir, filepath.FromSlash(icon.rel))
		entry := clicore.IconCatalogEntry{ID: item.ID, Model: model, Icon: icon.uri, Output: dst}
		if prev, dup := written[icon.rel]; dup {
			if prev.model != model {
				return clicore.Usagef("%s: icon %s is also item %q's, drawn from %s, not %s; give one of them its own icon", at, icon.uri, prev.id, prev.model, model)
			}
			entry.SharedWith = prev.id
			doc.Items = append(doc.Items, entry)
			continue
		}
		if err := clibakemaps.RequireModelVars(c.Vars, model); err != nil {
			return err
		}
		ie, ds, err := bake(model, dst)
		if err != nil {
			return fmt.Errorf("%s model %s: %w", at, model, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) {
			return finish()
		}
		written[icon.rel] = writer{item.ID, model}
		entry.FillRatio = ie.FillRatio
		entry.PixelHash = ie.PixelHash
		doc.Items = append(doc.Items, entry)
		if !icon.keep {
			icons[item.ID] = icon.uri
		}
		if !jsonOut {
			fmt.Fprintln(a.Stdout, dst)
		}
	}
	doc.Count = len(written)

	if f.rewrite != "" {
		out, err := rewriteCatalogIcons(data, icons)
		if err != nil {
			return fmt.Errorf("%s: %w", f.catalog, err)
		}
		if err := mediaexr.WriteFileAtomic(f.rewrite, func(w io.Writer) error {
			_, err := w.Write(out)
			return err
		}); err != nil {
			return err
		}
		doc.Rewrite = f.rewrite
		doc.Rewritten = len(icons)
		if !jsonOut {
			fmt.Fprintln(a.Stdout, f.rewrite)
		}
	}
	return finish()
}

// catalogIconOf returns where item's icon goes: its asset: path when the catalog names a .png there, else icons/<id>.png, with why the catalog's own icon could not be used.
func catalogIconOf(item inventory.ItemDef) (catalogItemIcon, string) {
	def := catalogItemIcon{rel: path.Join(catalogIconDir, item.ID+".png")}
	def.uri = "asset:" + def.rel
	if item.Icon == "" {
		return def, ""
	}
	def.keep = true
	rel, ok := strings.CutPrefix(item.Icon, "asset:")
	switch {
	case !ok:
		return def, "is not an asset: URI"
	case !strings.EqualFold(path.Ext(rel), ".png"):
		return def, "is not a .png file"
	case !filepath.IsLocal(filepath.FromSlash(rel)) || strings.Contains(rel, `\`):
		return def, "leaves the game's resources"
	}
	return catalogItemIcon{rel: path.Clean(rel), uri: item.Icon, keep: true}, ""
}

// findCatalogModel returns the first <id><suffix> file in dir, or "" when there is none.
func findCatalogModel(dir, id string) (string, error) {
	for _, suffix := range catalogModelSuffixes {
		p := filepath.Join(dir, filepath.FromSlash(id)+suffix)
		info, err := os.Stat(p)
		switch {
		case err == nil && !info.IsDir():
			return p, nil
		case err != nil && !os.IsNotExist(err):
			return "", err
		}
	}
	return "", nil
}

// readModelMap reads a -model-map file, an id: path mapping, into model paths resolved against the file's directory; every id must be one of cat's items and every path must exist.
func readModelMap(file string, cat *inventory.Catalog) (map[string]string, error) {
	if file == "" {
		return nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var m map[string]string
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, clicore.Usagef("-model-map %s: want a mapping of item ids to model paths: %v", file, err)
	}
	out := make(map[string]string, len(m))
	for id, p := range m {
		if !cat.Has(id) {
			return nil, clicore.Usagef("-model-map %s: %q is not an item of the catalog", file, id)
		}
		if p == "" {
			return nil, clicore.Usagef("-model-map %s: item %q maps to an empty path", file, id)
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.Dir(file), filepath.FromSlash(p))
		}
		if _, err := os.Stat(p); err != nil {
			return nil, clicore.Usagef("-model-map %s: item %q: %v", file, id, err)
		}
		out[id] = p
	}
	return out, nil
}

// rewriteCatalogIcons returns the catalog data with each item in icons given its icon, set where the item writes an empty one or added after its name (or id), keeping the rest of the document and its comments; the result must still parse as a catalog.
func rewriteCatalogIcons(data []byte, icons map[string]string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the catalog is not a YAML mapping")
	}
	items := mappingValue(root.Content[0], "items")
	if items == nil || items.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("the catalog has no items list")
	}
	for _, it := range items.Content {
		if it.Kind != yaml.MappingNode {
			continue
		}
		id := mappingValue(it, "id")
		if id == nil {
			continue
		}
		uri, ok := icons[id.Value]
		if !ok {
			continue
		}
		if v := mappingValue(it, "icon"); v != nil {
			v.Value, v.Tag, v.Style = uri, "!!str", 0
			continue
		}
		at := len(it.Content)
		for i := 0; i+1 < len(it.Content); i += 2 {
			if k := it.Content[i].Value; k == "id" || k == "name" || k == "description" {
				at = i + 2
			}
		}
		key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "icon"}
		val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: uri}
		it.Content = append(it.Content[:at], append([]*yaml.Node{key, val}, it.Content[at:]...)...)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	if _, err := inventory.Parse(buf.Bytes()); err != nil {
		return nil, fmt.Errorf("rewritten catalog no longer parses: %w", err)
	}
	return buf.Bytes(), nil
}

// mappingValue returns the value of key in the mapping node m, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
