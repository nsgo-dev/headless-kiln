// Package assetgraph is kiln assetgraph: the files of a project directory and the references between them, read by NSGo Game's reference scanner for its own formats and by kiln's for its sidecars, glTF binaries and pipelines, with the files no root reaches, the references that name no file, the textures and materials stored more than once, and how much each folder and root weighs, and the NSGo Game asset groups manifest planned from it, checked against it and laid out in mini game packages.
package assetgraph

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/lfs"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/refs"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Fields kiln adds to NSGo Game's (refs.Field*) in Edge.Field and Missing.Field.
const (
	// FieldSidecar is the edge from a file to a sidecar named after it (<file>.import.yaml, <file>.gen.yaml) or to the kiln-asset.yaml beside it.
	FieldSidecar = "sidecar"
	// FieldLightmaps is the edge from a scene to the <scene>.lightmaps.yaml scene.Load reads beside it.
	FieldLightmaps = "lightmaps sidecar"
	// FieldSource is the edge from a .glb or .gltf to the kiln source of the same name beside it that builds it.
	FieldSource = "source"
	// FieldPipeline is the edge from a pipeline output to its step's inputs and to the pipeline file.
	FieldPipeline = "pipeline"
	// FieldLink is the edge from a *.link.yaml to the model it links, which kiln link builds the .glb of the same name beside it from.
	FieldLink = "link"
)

// PipelineStep is one step of a *.pipeline.yaml file, as Options.Pipeline reads it.
type PipelineStep struct {
	Name string
	Line int
	// Inputs and Outputs are slash-separated paths relative to the pipeline file's directory; an input may be a directory.
	Inputs, Outputs []string
}

// Options configures Build.
type Options struct {
	// Roots are the files reachability starts from: slash-separated paths or path.Match patterns relative to the directory. None means every scene, cutscene and game.yaml, and every Go file that embeds files (//go:embed).
	Roots []string
	// Pipeline reads the *.pipeline.yaml file at an operating-system path into its steps; nil, or an error, leaves the file without edges.
	Pipeline func(file string) ([]PipelineStep, error)
}

// Report is what Build found. Every path is slash-separated and relative to the directory; every list is sorted, so the same files give the same report.
type Report struct {
	Roots []string `json:"roots"`
	// Files are the asset files: those a scanner read or an edge reaches, and every other file of an asset or model format.
	Files              []File            `json:"files"`
	Edges              []Edge            `json:"edges"`
	Missing            []Missing         `json:"missing"`
	Unused             []string          `json:"unused"`
	UnusedBytes        int64             `json:"unusedBytes"`
	DuplicateTextures  []TextureGroup    `json:"duplicateTextures"`
	DuplicateMaterials []MaterialGroup   `json:"duplicateMaterials"`
	Folders            []Size            `json:"folders"`
	RootSizes          []Size            `json:"rootSizes"`
	TotalBytes         int64             `json:"totalBytes"`
	LFSPointers        []LFSPointer      `json:"lfsPointers"`
	Warnings           []diag.Diagnostic `json:"-"`

	// g is the graph Build read, which Groups and CheckGroups follow.
	g *graph
}

// LFSPointer is a file that is a Git LFS pointer whose content was not fetched. Build reads none of its content, so its references are only those other files make to it.
type LFSPointer struct {
	// Path is the pointer file.
	Path string `json:"path"`
	// OID is the SHA-256 object ID the pointer records.
	OID string `json:"oid"`
	// Size is the byte length of the content the pointer stands for.
	Size int64 `json:"size"`
	// ReferencedBy are the files that reference it, the pipeline file for a step's input among them.
	ReferencedBy []string `json:"referencedBy"`
	// Roots are the roots that reach it, such as the scenes that need it.
	Roots []string `json:"roots"`
}

// File is one asset file.
type File struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
	// Kind is what NSGo Game's scanner read it as (refs.FileKind), or else its lower-case extension without the dot.
	Kind string `json:"kind"`
	// Used reports whether a root reaches it.
	Used bool `json:"used"`
}

// Edge is one reference from a file to another that exists.
type Edge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Field string `json:"field"`
	// File is where the reference is written when that is not From, as for pipeline edges.
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
}

// Missing is a reference that names no file in the directory.
type Missing struct {
	File  string `json:"file"`
	Line  int    `json:"line,omitempty"`
	Field string `json:"field"`
	Value string `json:"value"`
	// Target is the path Value names from the referring file's folder, or "" when it leads outside the directory or is absolute.
	Target string `json:"target,omitempty"`
	// ProducedBy names the pipeline file and step that write Target, which has not been built.
	ProducedBy string `json:"producedBy,omitempty"`
	// BuiltFrom is the kiln source of the same name beside Target, a .glb or .gltf, that builds it.
	BuiltFrom string `json:"builtFrom,omitempty"`
}

// Size is the weight of a folder (every file under it) or of a root (every file it reaches, itself included).
type Size struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// graph holds Build's working state.
type graph struct {
	dir      string
	opts     Options
	proj     *refs.Project
	paths    []string
	exists   map[string]bool
	sizes    map[string]int64
	read     map[string]refs.FileKind
	edges    map[Edge]bool
	adj      map[string][]string
	missing  []Missing
	produced map[string]string
	ds       []diag.Diagnostic
	glbs     map[string]*gltfDoc
	pointers map[string]lfs.Pointer
}

// Build scans dir and reports its asset graph.
func Build(dir string, opts Options) (*Report, error) {
	proj, err := refs.Scan(os.DirFS(dir))
	if err != nil {
		return nil, err
	}
	g := &graph{
		dir: dir, opts: opts, proj: proj, paths: proj.Paths(),
		exists: map[string]bool{}, sizes: map[string]int64{}, read: map[string]refs.FileKind{},
		edges: map[Edge]bool{}, adj: map[string][]string{}, produced: map[string]string{}, glbs: map[string]*gltfDoc{}, pointers: map[string]lfs.Pointer{},
	}
	for _, p := range g.paths {
		g.exists[p] = true
		if info, err := os.Stat(g.osPath(p)); err == nil {
			g.sizes[p] = info.Size()
			if info.Size() <= lfs.PointerPrefixSize {
				if ptr, ok := lfsguard.Sniff(g.osPath(p)); ok {
					g.pointers[p] = ptr
				}
			}
		}
	}
	for _, f := range proj.Files {
		g.read[f.Path] = f.Kind
	}
	roots, err := g.roots()
	if err != nil {
		return nil, err
	}
	g.scanPipelines()
	g.scanRefs()
	g.scanKilnFiles()
	g.scanSidecars()
	return g.report(roots), nil
}

func (g *graph) osPath(p string) string { return filepath.Join(g.dir, filepath.FromSlash(p)) }

// roots resolves Options.Roots, or picks the default ones.
func (g *graph) roots() ([]string, error) {
	var out []string
	if len(g.opts.Roots) == 0 {
		embeds := map[string]bool{}
		for _, r := range g.proj.Refs {
			if strings.HasSuffix(r.File, ".go") {
				embeds[r.File] = true
			}
		}
		for _, p := range g.paths {
			if isSceneFile(p) || hasSuffixFold(p, ".cutscene.yaml", ".cutscene.yml") || g.read[p] == refs.KindProject || embeds[p] {
				out = append(out, p)
			}
		}
		return out, nil
	}
	for _, pat := range g.opts.Roots {
		pat = path.Clean(filepath.ToSlash(pat))
		if _, err := path.Match(pat, ""); err != nil {
			return nil, fmt.Errorf("root %q: %w", pat, err)
		}
		n := 0
		for _, p := range g.paths {
			if ok, _ := path.Match(pat, p); ok {
				out = append(out, p)
				n++
			}
		}
		if n == 0 {
			return nil, fmt.Errorf("root %q names no file in %s", pat, g.dir)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// addEdge records a reference from from to to, which exists.
func (g *graph) addEdge(from, to, field, file string, line int) {
	if file == from {
		file = ""
	}
	e := Edge{From: from, To: to, Field: field, File: file, Line: line}
	if g.edges[e] {
		return
	}
	g.edges[e] = true
	g.adj[from] = append(g.adj[from], to)
}

// link records a reference that file writes as value at line, whose path from the file is target ("" when it leaves the directory): an edge when target exists, otherwise a missing reference unless output says the file need not exist.
func (g *graph) link(from, file string, line int, field, value, target string, output bool) {
	switch {
	case target != "" && g.exists[target]:
		g.addEdge(from, target, field, file, line)
	case output:
	default:
		g.missing = append(g.missing, Missing{File: file, Line: line, Field: field, Value: value, Target: target})
		if target != "" {
			g.adj[from] = append(g.adj[from], target)
			if src := g.sourceOf(target); src != "" {
				g.addEdge(target, src, FieldSource, target, 0)
			}
		}
	}
}

// resolveUp finds value, a project path file writes, from file's folder or the nearest folder above it that has it: kiln resolves a scene's assets from the scene's folder and NSGo Game from the project root, and both are among them. With none, it is the path from file's folder.
func (g *graph) resolveUp(file, value string) string {
	if value == "" || strings.ContainsRune(value, '\\') || path.IsAbs(value) || filepath.IsAbs(value) {
		return ""
	}
	first := ""
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		c := path.Join(dir, value)
		if inside(c) {
			if g.exists[c] {
				return c
			}
			if first == "" && dir == path.Dir(file) {
				first = c
			}
		}
		if dir == "." {
			return first
		}
	}
}

// fromFile is value, a path relative to file's folder, as glTF, OBJ and Tiled write them.
func fromFile(file, value string) string {
	if value == "" || strings.ContainsRune(value, '\\') || path.IsAbs(value) || filepath.IsAbs(value) {
		return ""
	}
	if c := path.Join(path.Dir(file), value); inside(c) {
		return c
	}
	return ""
}

func inside(p string) bool { return p != ".." && !strings.HasPrefix(p, "../") }

// isURI reports a value that names no local file.
func isURI(v string) bool { return strings.Contains(v, "://") || strings.HasPrefix(v, "data:") }

// scanRefs turns NSGo Game's references into edges.
func (g *graph) scanRefs() {
	for _, r := range g.proj.Refs {
		// A pipeline file is kiln's; a scanner reading it as a data table would take its outputs for missing files.
		if isURI(r.Value) || isPipelineFile(r.File) {
			continue
		}
		if r.Dir {
			if r.Target == "" {
				continue
			}
			for _, p := range g.paths {
				if r.Target == "." || strings.HasPrefix(p, r.Target+"/") {
					g.addEdge(r.File, p, r.Field, r.File, r.Line)
				}
			}
			continue
		}
		var target string
		if r.FromFile {
			target = r.Target
		} else {
			target = g.resolveUp(r.File, r.Value)
		}
		g.link(r.File, r.File, r.Line, r.Field, r.Value, target, r.Output)
	}
}

// kilnSuffixes are the kiln formats NSGo Game's scanner does not know, read for every string that names a file.
var kilnSuffixes = []string{".sculpt", ".cad", ".assembly", ".reference", ".texture", ".character", ".strokes", ".localize", ".pose", ".gen", ".batch", ".link"}

// fileExts are the extensions a string value in a kiln file must have to count as a reference, so names with dots are not taken for missing files.
var fileExts = map[string]bool{}

func init() {
	for _, e := range []string{
		"yaml", "yml", "json", "glb", "gltf", "bin", "obj", "mtl", "stl", "ply", "vox", "fbx", "blend", "3mf", "usd", "usda", "usdc", "usdz", "abc", "bvh", "step", "stp",
		"png", "jpg", "jpeg", "webp", "gif", "bmp", "tga", "ktx2", "dds", "hdr", "exr", "cube", "svg",
		"wav", "ogg", "mp3", "flac", "ttf", "otf", "woff", "woff2", "fnt", "csv", "po", "xlf", "xliff", "splat", "ies",
	} {
		fileExts["."+e] = true
	}
}

// modelExts are model and texture formats listed as assets beside those NSGo Game counts (refs.IsAssetPath).
var modelExts = []string{".obj", ".mtl", ".stl", ".ply", ".vox", ".fbx", ".blend", ".3mf", ".usd", ".usda", ".usdc", ".usdz", ".abc", ".bvh", ".bin", ".hdr", ".exr", ".dds", ".tga", ".splat", ".yaml", ".yml"}

func isKilnFile(p string) bool {
	for _, s := range kilnSuffixes {
		if hasSuffixFold(p, s+".yaml", s+".yml") {
			return true
		}
	}
	return false
}

func isPipelineFile(p string) bool { return hasSuffixFold(p, ".pipeline.yaml", ".pipeline.yml") }

func isLinkFile(p string) bool { return hasSuffixFold(p, ".link.yaml", ".link.yml") }

func isSceneFile(p string) bool { return hasSuffixFold(p, ".scene.yaml", ".scene.yml") }

func hasSuffixFold(p string, suffixes ...string) bool {
	l := strings.ToLower(p)
	for _, s := range suffixes {
		if strings.HasSuffix(l, s) {
			return true
		}
	}
	return false
}

// scanKilnFiles reads the kiln formats, the YAML NSGo Game's scanner did not read, OBJ and MTL files and glTF binaries.
func (g *graph) scanKilnFiles() {
	for _, p := range g.paths {
		if _, ok := g.pointers[p]; ok {
			continue
		}
		ext := strings.ToLower(path.Ext(p))
		switch {
		case ext == ".glb":
			g.scanGLB(p)
			continue
		case ext == ".gltf":
			g.scanGLTF(p)
			continue
		case ext == ".obj" || ext == ".mtl":
		case (ext == ".yaml" || ext == ".yml") && !isPipelineFile(p) && (isKilnFile(p) || g.read[p] == ""):
		default:
			continue
		}
		data, err := os.ReadFile(g.osPath(p))
		if err != nil {
			g.warn(p, diag.CodeParse, err.Error())
			continue
		}
		for _, r := range FileRefs(p, data) {
			if isURI(r.Value) {
				continue
			}
			if ext == ".obj" || ext == ".mtl" {
				g.link(p, p, r.Line, r.Field, r.Value, fromFile(p, r.Value), false)
				continue
			}
			if !fileExts[strings.ToLower(path.Ext(r.Value))] {
				continue
			}
			if isLinkFile(p) && r.Field == "source" {
				// A link's source is relative to the link file alone, as kiln link reads it.
				g.link(p, p, r.Line, FieldLink, r.Value, fromFile(p, r.Value), false)
				continue
			}
			g.link(p, p, r.Line, r.Field, r.Value, g.resolveUp(p, r.Value), false)
		}
	}
}

// gltfDoc is the part of a glTF document Build reads: external files, images and materials.
type gltfDoc struct {
	Buffers []struct {
		URI string `json:"uri"`
	} `json:"buffers"`
	Images []struct {
		URI        string `json:"uri"`
		BufferView *int   `json:"bufferView"`
	} `json:"images"`
	Textures []struct {
		Source     *int                       `json:"source"`
		Extensions map[string]json.RawMessage `json:"extensions"`
	} `json:"textures"`
	Materials []map[string]json.RawMessage `json:"materials"`
	// embedded are the images the file embeds, decoded, by image index.
	embedded map[int]mediatexpack.EmbeddedImage
}

func (g *graph) scanGLB(p string) {
	data, err := os.ReadFile(g.osPath(p))
	if err != nil {
		g.warn(p, diag.CodeParse, err.Error())
		return
	}
	js, _, err := mediatexpack.SplitGLB(p, data)
	if err != nil {
		g.warn(p, diag.CodeParse, err.Error())
		return
	}
	doc := &gltfDoc{embedded: map[int]mediatexpack.EmbeddedImage{}}
	if err := json.Unmarshal(js, doc); err != nil {
		g.warn(p, diag.CodeParse, fmt.Sprintf("%s: glTF JSON: %v", p, err))
		return
	}
	imgs, err := mediatexpack.GLBImages(p, data)
	if err != nil {
		g.warn(p, diag.CodeParse, err.Error())
	}
	for _, im := range imgs {
		doc.embedded[im.Index] = im
	}
	g.glbs[p] = doc
	g.linkGLTFURIs(p, doc)
}

// scanGLTF reads a .gltf for its materials; NSGo Game's scanner already follows its files.
func (g *graph) scanGLTF(p string) {
	data, err := os.ReadFile(g.osPath(p))
	if err != nil {
		g.warn(p, diag.CodeParse, err.Error())
		return
	}
	doc := &gltfDoc{embedded: map[int]mediatexpack.EmbeddedImage{}}
	if json.Unmarshal(data, doc) != nil {
		return
	}
	g.glbs[p] = doc
	if g.read[p] == "" {
		g.linkGLTFURIs(p, doc)
	}
}

func (g *graph) linkGLTFURIs(p string, doc *gltfDoc) {
	link := func(field, uri string) {
		if uri == "" || isURI(uri) {
			return
		}
		v := uri
		if u, err := url.PathUnescape(uri); err == nil {
			v = u
		}
		g.link(p, p, 0, field, uri, fromFile(p, v), false)
	}
	for _, b := range doc.Buffers {
		link("buffer", b.URI)
	}
	for _, im := range doc.Images {
		link("image", im.URI)
	}
}

// scanPipelines makes each pipeline output depend on its step's inputs and on the pipeline file.
func (g *graph) scanPipelines() {
	if g.opts.Pipeline == nil {
		return
	}
	for _, pf := range g.paths {
		if !isPipelineFile(pf) {
			continue
		}
		steps, err := g.opts.Pipeline(g.osPath(pf))
		if err != nil {
			g.warn(pf, "pipeline", fmt.Sprintf("pipeline not followed: %v", err))
			continue
		}
		base := path.Dir(pf)
		for _, s := range steps {
			for _, o := range s.Outputs {
				out := path.Join(base, o)
				if !inside(out) {
					continue
				}
				if _, ok := g.produced[out]; !ok {
					g.produced[out] = pf + " step " + s.Name
				}
				g.addEdge(out, pf, FieldPipeline, pf, s.Line)
				for _, in := range s.Inputs {
					target := path.Join(base, in)
					if !inside(target) {
						continue
					}
					if !g.exists[target] {
						if under := g.under(target); len(under) > 0 {
							for _, u := range under {
								g.addEdge(out, u, FieldPipeline, pf, s.Line)
							}
							continue
						}
					}
					g.link(out, pf, s.Line, FieldPipeline, in, target, false)
				}
			}
		}
	}
}

// under lists the files inside folder dir.
func (g *graph) under(dir string) []string {
	var out []string
	for _, p := range g.paths {
		if strings.HasPrefix(p, dir+"/") {
			out = append(out, p)
		}
	}
	return out
}

// sourceSuffixes are the kiln sources a .glb or .gltf of the same name beside them is built from.
var sourceSuffixes = []string{".sculpt.yaml", ".cad.yaml", ".assembly.yaml", ".character.yaml", ".link.yaml", ".link.yml"}

// scanSidecars links files to the sidecars named after them and models to the sources beside them.
func (g *graph) scanSidecars() {
	for _, p := range g.paths {
		for _, s := range []string{importsettings.Suffix, ".gen.yaml"} {
			if g.exists[p+s] {
				g.addEdge(p, p+s, FieldSidecar, p, 0)
			}
		}
		if isSceneFile(p) {
			if lm := render3d.LightmapSidecarPath(p); lm != p && g.exists[lm] {
				g.addEdge(p, lm, FieldLightmaps, p, 0)
			}
		}
		if src := g.sourceOf(p); src != "" {
			g.addEdge(p, src, FieldSource, p, 0)
		}
		if path.Base(p) != "kiln-asset.yaml" && g.isAsset(p) {
			if side := path.Join(path.Dir(p), "kiln-asset.yaml"); g.exists[side] {
				g.addEdge(p, side, FieldSidecar, p, 0)
			}
		}
	}
}

// sourceOf is the kiln source beside p, a .glb or .gltf, of the same name, or "".
func (g *graph) sourceOf(p string) string {
	if ext := strings.ToLower(path.Ext(p)); ext != ".glb" && ext != ".gltf" {
		return ""
	}
	stem := strings.TrimSuffix(p, path.Ext(p))
	for _, s := range sourceSuffixes {
		if g.exists[stem+s] {
			return stem + s
		}
	}
	return ""
}

// isAsset reports whether p is listed among the asset files.
func (g *graph) isAsset(p string) bool {
	if path.Base(p) == refs.IndexFileName {
		return false
	}
	if g.read[p] != "" || g.proj.IsAsset(p) {
		return true
	}
	ext := strings.ToLower(path.Ext(p))
	return slices.Contains(modelExts, ext) || imageExts[ext]
}

func (g *graph) warn(file, code, msg string) {
	g.ds = append(g.ds, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageParse, File: file, Message: msg})
}

// reach returns every node from reaches, itself included.
func (g *graph) reach(from ...string) map[string]bool {
	seen := map[string]bool{}
	queue := slices.Clone(from)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p] {
			continue
		}
		seen[p] = true
		queue = append(queue, g.adj[p]...)
	}
	return seen
}

func (g *graph) report(roots []string) *Report {
	r := &Report{Roots: roots, Warnings: g.ds, g: g}
	if r.Roots == nil {
		r.Roots = []string{}
	}
	used := g.reach(roots...)
	inGraph := map[string]bool{}
	for e := range g.edges {
		inGraph[e.From], inGraph[e.To] = true, true
		r.Edges = append(r.Edges, e)
	}
	slices.SortFunc(r.Edges, func(a, b Edge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Field, b.Field), cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	for _, p := range g.paths {
		if !g.isAsset(p) && !(inGraph[p] && g.exists[p]) && !slices.Contains(roots, p) {
			continue
		}
		kind := string(g.read[p])
		if kind == "" {
			kind = strings.TrimPrefix(strings.ToLower(path.Ext(p)), ".")
		}
		r.Files = append(r.Files, File{Path: p, Bytes: g.sizes[p], Kind: kind, Used: used[p]})
		if !used[p] {
			r.Unused = append(r.Unused, p)
			r.UnusedBytes += g.sizes[p]
		}
	}
	slices.SortFunc(g.missing, func(a, b Missing) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Value, b.Value), cmp.Compare(a.Field, b.Field))
	})
	g.missing = slices.Compact(g.missing)
	for i := range g.missing {
		m := &g.missing[i]
		m.ProducedBy = g.produced[m.Target]
		m.BuiltFrom = g.sourceOf(m.Target)
	}
	r.Missing = g.missing
	r.Folders = g.folderSizes()
	for _, p := range g.paths {
		r.TotalBytes += g.sizes[p]
	}
	for _, root := range roots {
		s := Size{Path: root}
		for p := range g.reach(root) {
			if g.exists[p] {
				s.Files++
				s.Bytes += g.sizes[p]
			}
		}
		r.RootSizes = append(r.RootSizes, s)
	}
	r.DuplicateTextures, r.DuplicateMaterials = g.duplicates()
	r.LFSPointers = g.lfsPointers(roots)
	if r.Unused == nil {
		r.Unused = []string{}
	}
	if r.Files == nil {
		r.Files = []File{}
	}
	if r.Edges == nil {
		r.Edges = []Edge{}
	}
	if r.Missing == nil {
		r.Missing = []Missing{}
	}
	if r.RootSizes == nil {
		r.RootSizes = []Size{}
	}
	return r
}

// lfsPointers lists the pointer files with the files that reference them and the roots that reach them.
func (g *graph) lfsPointers(roots []string) []LFSPointer {
	out := []LFSPointer{}
	if len(g.pointers) == 0 {
		return out
	}
	reaches := make([]map[string]bool, len(roots))
	for i, root := range roots {
		reaches[i] = g.reach(root)
	}
	for _, p := range sortedKeys(g.pointers) {
		ptr := g.pointers[p]
		lp := LFSPointer{Path: p, OID: ptr.OID, Size: ptr.Size, ReferencedBy: []string{}, Roots: []string{}}
		for e := range g.edges {
			if e.To != p || e.From == p {
				continue
			}
			lp.ReferencedBy = append(lp.ReferencedBy, e.From)
			if e.Field == FieldPipeline && e.File != "" {
				lp.ReferencedBy = append(lp.ReferencedBy, e.File)
			}
		}
		slices.Sort(lp.ReferencedBy)
		lp.ReferencedBy = slices.Compact(lp.ReferencedBy)
		for i, root := range roots {
			if reaches[i][p] {
				lp.Roots = append(lp.Roots, root)
			}
		}
		out = append(out, lp)
	}
	return out
}

// folderSizes sums every file under each folder, the directory itself as ".".
func (g *graph) folderSizes() []Size {
	sizes := map[string]*Size{}
	for _, p := range g.paths {
		for dir := path.Dir(p); ; dir = path.Dir(dir) {
			s := sizes[dir]
			if s == nil {
				s = &Size{Path: dir}
				sizes[dir] = s
			}
			s.Files++
			s.Bytes += g.sizes[p]
			if dir == "." {
				break
			}
		}
	}
	out := make([]Size, 0, len(sizes))
	for _, s := range sizes {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b Size) int { return cmp.Compare(a.Path, b.Path) })
	return out
}
