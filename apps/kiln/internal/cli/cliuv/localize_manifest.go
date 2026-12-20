package cliuv

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// manifestFlag is -manifest: alone it writes the default file in -o, and -manifest=<file> names the file.
type manifestFlag struct {
	on   bool
	path string
}

func (f *manifestFlag) String() string {
	if f == nil || f.path == "" {
		return ""
	}
	return f.path
}

func (f *manifestFlag) Set(v string) error {
	if b, err := strconv.ParseBool(v); err == nil {
		f.on, f.path = b, ""
		return nil
	}
	f.on, f.path = true, v
	return nil
}

func (f *manifestFlag) IsBoolFlag() bool { return true }

// assetManifestPlan is what kiln localize -manifest checked before baking.
type assetManifestPlan struct {
	path, root string
	// prefix is -o relative to root.
	prefix string
	// locales maps each locale to expect, by its kiln name, to its manifest locale; order lists the manifest locales.
	locales map[string]string
	order   []string
	base    string
	dirs    []string // -manifest-dir as given
	old     *l10n.AssetManifest
	// variants are the baked files, added during the bake.
	variants []localize.AssetVariant
}

// planAssetManifest checks the -manifest flags against the locales to expect before anything is baked.
func planAssetManifest(f manifestFlag, out, root, base string, dirs, locales []string) (*assetManifestPlan, error) {
	p := &assetManifestPlan{path: f.path, root: root, dirs: dirs, locales: map[string]string{}}
	if p.path == "" {
		p.path = filepath.Join(out, localize.DefaultAssetManifest)
	}
	if p.root == "" {
		p.root = filepath.Dir(p.path)
	}
	var err error
	if p.prefix, err = localize.RootPath(p.root, out); err != nil {
		return nil, clicore.Usagef("-o: %v; pass a -manifest-root that holds it", err)
	}
	seen := map[string]string{}
	for _, l := range locales {
		ml, err := localize.ManifestLocale(l)
		if err != nil {
			return nil, clicore.Usagef("-manifest: %v", err)
		}
		if other, dup := seen[ml]; dup {
			return nil, clicore.Usagef("-manifest: locales %q and %q are both %s", other, l, ml)
		}
		seen[ml] = l
		p.locales[l] = ml
		p.order = append(p.order, ml)
	}
	for _, d := range dirs {
		st, err := os.Stat(d)
		if err != nil {
			return nil, clicore.Usagef("-manifest-dir: %v", err)
		}
		if !st.IsDir() {
			return nil, clicore.Usagef("-manifest-dir %s is not a directory", d)
		}
		if _, err := localize.RootPath(p.root, d); err != nil {
			return nil, clicore.Usagef("-manifest-dir: %v; pass a -manifest-root that holds it", err)
		}
	}
	data, err := os.ReadFile(p.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if p.old, err = l10n.ParseAssetManifest(data); err != nil {
			return nil, clicore.Usagef("%v", loaderr.WithFile(err, p.path))
		}
	}
	switch {
	case base != "":
		if p.base, err = localize.ManifestLocale(base); err != nil {
			return nil, clicore.Usagef("-manifest-base: %v", err)
		}
	case p.old != nil && p.old.BaseLocale != "":
		p.base = p.old.BaseLocale
	case len(p.order) > 0:
		p.base = p.order[0]
	}
	return p, nil
}

// bake records the file a locale baked, at rel below -o.
func (p *assetManifestPlan) bake(locale, rel string) {
	ml, ok := p.locales[locale]
	if !ok {
		return
	}
	file := path.Base(rel)
	p.variants = append(p.variants, localize.AssetVariant{Name: path.Join(p.prefix, file), Locale: ml, Path: path.Join(p.prefix, rel)})
}

// write scans the -manifest-dir folders, merges everything into the manifest and writes it; group names the reload group of the baked files.
func (p *assetManifestPlan) write(group string) (localize.AssetManifestReport, error) {
	u := localize.AssetUpdate{Base: p.base, Groups: map[string][]string{}, Exists: func(rel string) bool {
		_, err := os.Stat(filepath.Join(p.root, filepath.FromSlash(rel)))
		return err == nil
	}}
	for l := range p.locales {
		u.Owned = append(u.Owned, path.Join(p.prefix, l))
	}
	add := func(g string, vs []localize.AssetVariant) {
		for _, v := range vs {
			u.Variants = append(u.Variants, v)
			u.Groups[g] = append(u.Groups[g], v.Name)
		}
	}
	add(group, p.variants)
	for _, d := range p.dirs {
		rel, _ := localize.RootPath(p.root, d)
		vs, err := localize.ScanAssetDir(p.root, d, p.locales)
		if err != nil {
			return localize.AssetManifestReport{}, clicore.Usagef("-manifest-dir: %v", err)
		}
		u.Owned = append(u.Owned, rel)
		g := rel
		if g == "." {
			abs, _ := filepath.Abs(p.root)
			g = filepath.Base(abs)
		}
		add(g, vs)
	}
	m, rep, err := localize.MergeAssetManifest(p.old, u, p.order)
	if err != nil {
		return rep, err
	}
	rep.Path, rep.Root = p.path, p.root
	data, err := l10n.EncodeAssetManifest(m)
	if err != nil {
		return rep, err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return rep, err
	}
	return rep, mediaexr.WriteFile(p.path, data)
}
