package assetgraph

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/assets"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// SharedGroupPrefix starts the name of a group holding the files two or more roots share, followed by the first 12 hex digits of the SHA-256 of those roots, one per line.
const SharedGroupPrefix = "shared-"

// buildFields are the edges to files a game never loads: the sidecars that configure a file, the kiln source a model is built from, the model a link builds from and the pipeline steps that build it. Groups follows every other edge.
var buildFields = map[string]bool{FieldSidecar: true, FieldSource: true, FieldLink: true, FieldPipeline: true}

// GroupLabel is a label rule: Label goes on every group that holds a file Pattern matches.
type GroupLabel struct {
	Label string `json:"label"`

	// Pattern is kind:<kind> for the files of that File.Kind, a folder ending in / for every file under it, or else a path.Match pattern of a file's path.
	Pattern string `json:"pattern"`
}

// ParseGroupLabel reads a label rule written label=pattern.
func ParseGroupLabel(s string) (GroupLabel, error) {
	label, pattern, ok := strings.Cut(s, "=")
	if !ok || label == "" || pattern == "" {
		return GroupLabel{}, fmt.Errorf("label rule %q: write label=pattern, such as ui=ui/ or audio=kind:sound", s)
	}
	if strings.TrimSpace(label) != label {
		return GroupLabel{}, fmt.Errorf("label rule %q: the label has surrounding spaces", s)
	}
	if kind, ok := strings.CutPrefix(pattern, "kind:"); ok {
		if kind == "" {
			return GroupLabel{}, fmt.Errorf("label rule %q: kind: names no kind", s)
		}
	} else if _, err := path.Match(pattern, ""); err != nil {
		return GroupLabel{}, fmt.Errorf("label rule %q: %w", s, err)
	}
	return GroupLabel{Label: label, Pattern: pattern}, nil
}

func (l GroupLabel) matches(f File) bool {
	if kind, ok := strings.CutPrefix(l.Pattern, "kind:"); ok {
		return f.Kind == kind
	}
	if strings.HasSuffix(l.Pattern, "/") {
		return strings.HasPrefix(f.Path, l.Pattern)
	}
	ok, _ := path.Match(l.Pattern, f.Path)
	return ok
}

// GroupOptions configures Groups and CheckGroups.
type GroupOptions struct {
	// Labels are the label rules Groups applies.
	Labels []GroupLabel

	// MaxBytes is the most a group may hold; 0 sets no limit.
	MaxBytes int64

	// Manifest is the groups manifest's path relative to the directory, which is neither grouped nor checked.
	Manifest string
}

// AssetGroup is one group of a manifest with the files its globs select.
type AssetGroup struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels"`

	// Roots are the roots that load any of its files.
	Roots []string `json:"roots"`
	Files []string `json:"files"`

	// Bytes sums its files, an unfetched Git LFS file at the size of its content.
	Bytes int64 `json:"bytes"`
}

// GroupOverlap is a file the globs of more than one group select.
type GroupOverlap struct {
	Path   string   `json:"path"`
	Groups []string `json:"groups"`
}

// GroupReport is a groups manifest resolved against the asset graph. Every list is sorted, groups in manifest order.
type GroupReport struct {
	Groups []AssetGroup `json:"groups"`

	// Ungrouped are the asset files no group selects that a root loads or that no root reaches; files only the build reads (sidecars, kiln sources, pipelines) and Go files are left out.
	Ungrouped []string       `json:"ungrouped"`
	Overlaps  []GroupOverlap `json:"overlaps"`

	// Diagnostics are the findings; a diagnostic about a group has Field groups[<index>] and no File.
	Diagnostics []diag.Diagnostic `json:"-"`
}

func isGoFile(p string) bool { return hasSuffixFold(p, ".go") }

// runtimeAdj is the graph without the edges to files only the build reads.
func (g *graph) runtimeAdj() map[string][]string {
	adj := map[string][]string{}
	for e := range g.edges {
		if !buildFields[e.Field] {
			adj[e.From] = append(adj[e.From], e.To)
		}
	}
	return adj
}

// loads returns the files the game loads for root: every existing file but Go source that root reaches through runtime references, itself included.
func loads(adj map[string][]string, g *graph, root string) map[string]bool {
	out := map[string]bool{}
	seen := map[string]bool{}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		if g.exists[p] && !isGoFile(p) {
			out[p] = true
		}
		queue = append(queue, adj[p]...)
	}
	return out
}

// own returns the files root loads up to the other roots it reaches, which it returns as deps: those roots' files are their own groups'.
func own(adj map[string][]string, g *graph, root string, isRoot map[string]bool) (files, deps []string) {
	seen := map[string]bool{}
	queue := []string{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		if p != root && isRoot[p] {
			deps = append(deps, p)
			continue
		}
		if g.exists[p] && !isGoFile(p) {
			files = append(files, p)
		}
		queue = append(queue, adj[p]...)
	}
	slices.Sort(files)
	slices.Sort(deps)
	return files, deps
}

// literalGlob is a glob that path.Match matches against p alone.
func literalGlob(p string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(p)
}

// Groups plans an asset groups manifest from r, as Unity Addressables groups a project: each root's group holds the files only that root loads, and the files several roots share go into one shared group per set of roots sharing them (SharedGroupPrefix). A root stops at the other roots it reaches, which keep their own groups. Each group is labelled with every root that loads any of its files, so a game loads what a root needs by loading the groups carrying the root's label, and with the labels of the rules that match any of its files. Includes are the files' literal paths. It returns the manifest and what CheckGroups reports about it.
func Groups(r *Report, opts GroupOptions) (*assets.GroupsFile, *GroupReport, error) {
	g := r.g
	if g == nil {
		return nil, nil, errors.New("assetgraph: the report was not built by Build")
	}
	adj := g.runtimeAdj()
	isRoot := map[string]bool{}
	for _, root := range r.Roots {
		isRoot[root] = true
	}
	owners := map[string][]string{}
	deps := map[string][]string{}
	for _, root := range r.Roots {
		files, ds := own(adj, g, root, isRoot)
		deps[root] = ds
		for _, p := range files {
			if p != opts.Manifest {
				owners[p] = append(owners[p], root)
			}
		}
	}
	// needers[x] are the roots that load root x's own files: x and every root that reaches it.
	needers := map[string][]string{}
	for _, root := range r.Roots {
		seen := map[string]bool{}
		queue := []string{root}
		for len(queue) > 0 {
			x := queue[0]
			queue = queue[1:]
			if seen[x] {
				continue
			}
			seen[x] = true
			needers[x] = append(needers[x], root)
			queue = append(queue, deps[x]...)
		}
	}
	files := map[string]File{}
	for _, f := range r.Files {
		files[f.Path] = f
	}

	type planned struct {
		name   string
		roots  []string
		files  []string
		shared bool
	}
	bySet := map[string]*planned{}
	for _, p := range sortedKeys(owners) {
		set := owners[p]
		key := strings.Join(set, "\n")
		pg := bySet[key]
		if pg == nil {
			pg = &planned{name: set[0], roots: set}
			if len(set) > 1 {
				sum := sha256.Sum256([]byte(key))
				pg.name, pg.shared = SharedGroupPrefix+hex.EncodeToString(sum[:])[:12], true
			}
			bySet[key] = pg
		}
		pg.files = append(pg.files, p)
	}
	var order []*planned
	for _, pg := range bySet {
		order = append(order, pg)
	}
	slices.SortFunc(order, func(a, b *planned) int {
		if a.shared != b.shared {
			if a.shared {
				return 1
			}
			return -1
		}
		return strings.Compare(a.name, b.name)
	})

	f := &assets.GroupsFile{Version: assets.GroupsVersion}
	for _, pg := range order {
		var labels []string
		for _, x := range pg.roots {
			labels = append(labels, needers[x]...)
		}
		for _, rule := range opts.Labels {
			if slices.ContainsFunc(pg.files, func(p string) bool { return rule.matches(files[p]) }) {
				labels = append(labels, rule.Label)
			}
		}
		slices.Sort(labels)
		spec := assets.AssetGroupSpec{Name: pg.name, Labels: slices.Compact(labels)}
		for _, p := range pg.files {
			spec.Include = append(spec.Include, literalGlob(p))
		}
		f.Groups = append(f.Groups, spec)
	}
	if len(f.Groups) == 0 {
		return nil, nil, errors.New("no root loads a file, so there is no group to write")
	}
	return f, CheckGroups(r, f, opts), nil
}

// matchAny reports whether a glob of globs matches p as NSGo Game resolves a group's globs, with path.Match.
func matchAny(globs []string, p string) bool {
	for _, glob := range globs {
		if ok, _ := path.Match(glob, p); ok {
			return true
		}
	}
	return false
}

// CheckGroups resolves f's groups against r's asset files, as Unity Addressables' Analyze does: an asset file a root loads that no group selects is an error and one no root reaches a warning (asset-ungrouped), a file two groups select is an error (asset-in-two-groups), and so is a group over opts.MaxBytes (group-too-large).
func CheckGroups(r *Report, f *assets.GroupsFile, opts GroupOptions) *GroupReport {
	rep := &GroupReport{Groups: []AssetGroup{}, Ungrouped: []string{}, Overlaps: []GroupOverlap{}}
	sizes := map[string]int64{}
	for _, file := range r.Files {
		sizes[file.Path] = file.Bytes
	}
	for _, lp := range r.LFSPointers {
		sizes[lp.Path] = lp.Size
	}
	rootLoads := map[string]map[string]bool{}
	if r.g != nil {
		adj := r.g.runtimeAdj()
		for _, root := range r.Roots {
			rootLoads[root] = loads(adj, r.g, root)
		}
	}
	loadedBy := func(p string) []string {
		var out []string
		for _, root := range r.Roots {
			if rootLoads[root][p] {
				out = append(out, root)
			}
		}
		return out
	}
	in := map[string][]string{}
	for i, spec := range f.Groups {
		ag := AssetGroup{Name: spec.Name, Labels: append([]string{}, spec.Labels...), Roots: []string{}, Files: []string{}}
		for _, file := range r.Files {
			if matchAny(spec.Include, file.Path) && !matchAny(spec.Exclude, file.Path) {
				ag.Files = append(ag.Files, file.Path)
				ag.Bytes += sizes[file.Path]
				in[file.Path] = append(in[file.Path], spec.Name)
			}
		}
		for _, root := range r.Roots {
			if slices.ContainsFunc(ag.Files, func(p string) bool { return rootLoads[root][p] }) {
				ag.Roots = append(ag.Roots, root)
			}
		}
		if opts.MaxBytes > 0 && ag.Bytes > opts.MaxBytes {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeGroupTooLarge, Stage: diag.StageInspect, Field: fmt.Sprintf("groups[%d]", i),
				Message: fmt.Sprintf("asset group %q holds %s in %d files, past the %s limit", spec.Name, FormatBytes(ag.Bytes), len(ag.Files), FormatBytes(opts.MaxBytes)),
				Fix:     "split it with -root, or move the largest files to a group of their own",
			})
		}
		rep.Groups = append(rep.Groups, ag)
	}
	for _, file := range r.Files {
		if isGoFile(file.Path) || file.Path == opts.Manifest {
			continue
		}
		groups := in[file.Path]
		switch {
		case len(groups) > 1:
			rep.Overlaps = append(rep.Overlaps, GroupOverlap{Path: file.Path, Groups: groups})
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeAssetInTwoGroups, Stage: diag.StageInspect, File: file.Path,
				Message: fmt.Sprintf("in asset groups %s, so loading them loads it more than once", strings.Join(groups, ", ")),
				Fix:     "keep it in one group, or move it to a shared group the others' roots also load",
			})
		case len(groups) == 0:
			if by := loadedBy(file.Path); len(by) > 0 {
				rep.Ungrouped = append(rep.Ungrouped, file.Path)
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Severity: diag.Error, Code: diag.CodeAssetUngrouped, Stage: diag.StageInspect, File: file.Path,
					Message: fmt.Sprintf("in no asset group, though %s loads it", strings.Join(by, ", ")),
					Fix:     "add it to a group, or regenerate the manifest with kiln assetgraph -groups",
				})
			} else if !file.Used {
				rep.Ungrouped = append(rep.Ungrouped, file.Path)
				rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning, Code: diag.CodeAssetUngrouped, Stage: diag.StageInspect, File: file.Path,
					Message: "in no asset group: no root reaches it",
					Fix:     "delete it, or name it from a scene or with -root",
				})
			}
		}
	}
	return rep
}
