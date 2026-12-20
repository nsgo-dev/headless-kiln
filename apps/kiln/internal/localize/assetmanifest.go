package localize

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/l10n"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// DefaultAssetManifest is the file kiln localize -manifest writes in -o by default, named as NSGo Game's l10n documentation names a localized asset manifest.
const DefaultAssetManifest = "assets.yaml"

// ManifestLocale returns locale as an NSGo Game asset manifest writes it, a normalized BCP-47 tag such as pt-BR for pt_BR, or an error when the manifest cannot name it.
func ManifestLocale(locale string) (string, error) {
	norm := l10n.NormalizeLocale(locale)
	// l10n has no exported locale syntax check, so validate a manifest that holds only the locale.
	if norm == "" || l10n.ValidateAssetManifest(&l10n.AssetManifest{Version: l10n.AssetManifestVersion, BaseLocale: norm}) != nil {
		return "", fmt.Errorf("locale %q is not a BCP-47 tag, which an asset manifest needs", locale)
	}
	return norm, nil
}

// AssetVariant is one file of a localized asset: its logical name, its manifest locale and its path, both slash-separated and relative to the manifest's root.
type AssetVariant struct {
	Name   string
	Locale string
	Path   string
}

// RootPath returns p, a file or directory path, slash-separated and relative to root, or an error when p lies outside root, where a game reading root as an fs.FS cannot reach it.
func RootPath(root, p string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the manifest root %s", p, root)
	}
	return filepath.ToSlash(rel), nil
}

// ScanAssetDir lists the localized files under dir, a directory inside root: each file whose path below dir has a directory named after one of locales (the original locale names, matched once normalized). The variant's logical name is its path relative to root without that directory, and its locale the manifest locale in locales. Hidden files and directories are skipped, and so are files with no locale directory. The result is sorted by name, then locale.
func ScanAssetDir(root, dir string, locales map[string]string) ([]AssetVariant, error) {
	base, err := RootPath(root, dir)
	if err != nil {
		return nil, err
	}
	byNorm := map[string]string{}
	for loc, ml := range locales {
		byNorm[l10n.NormalizeLocale(loc)] = ml
	}
	var out []AssetVariant
	seen := map[[2]string]string{}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		segs := strings.Split(filepath.ToSlash(rel), "/")
		for i := 0; i < len(segs)-1; i++ {
			ml, ok := byNorm[l10n.NormalizeLocale(segs[i])]
			if !ok {
				continue
			}
			name := path.Join(append([]string{base}, append(slices.Clone(segs[:i]), segs[i+1:]...)...)...)
			v := AssetVariant{Name: name, Locale: ml, Path: path.Join(base, filepath.ToSlash(rel))}
			key := [2]string{v.Name, v.Locale}
			if other, dup := seen[key]; dup {
				return fmt.Errorf("%s and %s are both asset %s in locale %s", other, v.Path, v.Name, v.Locale)
			}
			seen[key] = v.Path
			out = append(out, v)
			break
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b AssetVariant) int {
		return strings.Compare(a.Name+"\x00"+a.Locale, b.Name+"\x00"+b.Locale)
	})
	return out, nil
}

// AssetUpdate is what kiln localize -manifest writes into an asset manifest.
type AssetUpdate struct {
	// Base is the manifest locale to write as base_locale; empty keeps the manifest's.
	Base string
	// Variants are the files Kiln baked or found; each replaces the manifest's path for its asset and locale.
	Variants []AssetVariant
	// Groups maps a reload group to the logical names added to it.
	Groups map[string][]string
	// Owned are slash-separated directories under the root that Kiln writes or scans: a variant the manifest already had there whose file Exists no longer reports is dropped, unless Variants replaces it.
	Owned  []string
	Exists func(path string) bool
}

// AssetFinding is a logical asset Kiln wrote that some locales lack.
type AssetFinding struct {
	Asset string `json:"asset"`
	// Locales are the locales without a variant (for a missing asset) or the only ones with one (for an orphan).
	Locales []string `json:"locales"`
}

// AssetManifestReport is how kiln localize -manifest left the asset manifest.
type AssetManifestReport struct {
	Path       string   `json:"path"`
	Root       string   `json:"root"`
	BaseLocale string   `json:"baseLocale"`
	Locales    []string `json:"locales"`
	// Assets counts the manifest's logical assets; Updated are the ones Kiln wrote, Kept counts the others, and Dropped are those left without a variant whose file exists.
	Assets  int      `json:"assets"`
	Updated []string `json:"updated"`
	Kept    int      `json:"kept"`
	Dropped []string `json:"dropped,omitempty"`
	Groups  []string `json:"groups,omitempty"`
	// Missing are updated assets the base locale has but other locales lack, so those fall back to the base; Orphans are updated assets only non-base locales have.
	Missing []AssetFinding `json:"missing,omitempty"`
	Orphans []AssetFinding `json:"orphans,omitempty"`
}

// MergeAssetManifest applies u to old (nil for a new manifest) and audits the assets u wrote against locales, the manifest locales to expect. It keeps every asset, variant and group member u does not replace, except the variants under u.Owned whose files are gone; old is not modified. The result is validated with l10n.ValidateAssetManifest.
func MergeAssetManifest(old *l10n.AssetManifest, u AssetUpdate, locales []string) (*l10n.AssetManifest, AssetManifestReport, error) {
	m := &l10n.AssetManifest{Version: l10n.AssetManifestVersion, Assets: map[string]map[string]string{}, Groups: map[string][]string{}}
	if old != nil {
		m.BaseLocale = old.BaseLocale
		for name, vs := range old.Assets {
			m.Assets[name] = maps.Clone(vs)
		}
		for g, names := range old.Groups {
			m.Groups[g] = slices.Clone(names)
		}
	}
	if u.Base != "" {
		m.BaseLocale = u.Base
	}
	var rep AssetManifestReport
	owned := func(p string) bool {
		for _, d := range u.Owned {
			if d == "." || p == d || strings.HasPrefix(p, d+"/") {
				return true
			}
		}
		return false
	}
	updated := map[string]bool{}
	for _, v := range u.Variants {
		updated[v.Name] = true
	}
	for _, vs := range m.Assets {
		for loc, p := range vs {
			if owned(p) && u.Exists != nil && !u.Exists(p) {
				delete(vs, loc)
			}
		}
	}
	for _, v := range u.Variants {
		if m.Assets[v.Name] == nil {
			m.Assets[v.Name] = map[string]string{}
		}
		m.Assets[v.Name][v.Locale] = v.Path
	}
	for _, name := range slices.Sorted(maps.Keys(m.Assets)) {
		if len(m.Assets[name]) == 0 {
			delete(m.Assets, name)
			rep.Dropped = append(rep.Dropped, name)
		}
	}
	for g, names := range m.Groups {
		m.Groups[g] = slices.DeleteFunc(names, func(n string) bool { return slices.Contains(rep.Dropped, n) })
	}
	for g, names := range u.Groups {
		for _, n := range names {
			if !slices.Contains(m.Groups[g], n) {
				m.Groups[g] = append(m.Groups[g], n)
			}
		}
	}
	for g, names := range m.Groups {
		slices.Sort(names)
		m.Groups[g] = names
	}
	if len(m.Assets) == 0 {
		m.Assets = nil
	}
	if len(m.Groups) == 0 {
		m.Groups = nil
	}
	if err := l10n.ValidateAssetManifest(m); err != nil {
		return nil, rep, err
	}

	rep.BaseLocale, rep.Locales = m.BaseLocale, slices.Clone(locales)
	rep.Assets, rep.Updated = len(m.Assets), slices.Sorted(maps.Keys(updated))
	rep.Kept = rep.Assets - len(rep.Updated)
	rep.Groups = slices.Sorted(maps.Keys(m.Groups))
	if rep.Updated == nil {
		rep.Updated = []string{}
	}
	for _, name := range rep.Updated {
		vs := m.Assets[name]
		if _, ok := vs[m.BaseLocale]; !ok {
			rep.Orphans = append(rep.Orphans, AssetFinding{Asset: name, Locales: slices.Sorted(maps.Keys(vs))})
			continue
		}
		var lack []string
		for _, loc := range locales {
			if _, ok := vs[loc]; !ok {
				lack = append(lack, loc)
			}
		}
		if len(lack) > 0 {
			rep.Missing = append(rep.Missing, AssetFinding{Asset: name, Locales: lack})
		}
	}
	return m, rep, nil
}

// Diagnostics are the report's findings: a localize-asset-missing warning for each asset some locales lack and a localize-asset-orphan note for each the base locale lacks, located at the manifest.
func (r AssetManifestReport) Diagnostics() []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, f := range r.Missing {
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLocalizeAssetMissing, Stage: diag.StageBuild, File: r.Path, Field: "assets." + f.Asset,
			Message: fmt.Sprintf("asset %s has a %s variant but none for %s, which fall back to %s", f.Asset, r.BaseLocale, strings.Join(f.Locales, ", "), r.BaseLocale),
			Fix:     fmt.Sprintf("add the file for each locale beside the %s one", r.BaseLocale)})
	}
	for _, f := range r.Orphans {
		msg := fmt.Sprintf("asset %s has variants only for %s", f.Asset, strings.Join(f.Locales, ", "))
		if r.BaseLocale == "" {
			msg += ", and the manifest has no base_locale to fall back to"
		} else {
			msg += fmt.Sprintf(" and none for the base locale %s, so other locales resolve nothing", r.BaseLocale)
		}
		ds = append(ds, diag.Diagnostic{Severity: diag.Info, Code: diag.CodeLocalizeAssetOrphan, Stage: diag.StageBuild, File: r.Path, Field: "assets." + f.Asset, Message: msg,
			Fix: "add the base locale's file, or remove the asset if it is left over"})
	}
	return ds
}
