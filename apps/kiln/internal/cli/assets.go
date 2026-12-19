package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/gif" // decode GIF previews
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "golang.org/x/image/webp" // decode Poly Pizza's WebP previews

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/assets"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

var assetsCommand = &command{
	name:    "assets",
	args:    "search <words...> | get <source>:<id> | thumb <source>:<id> | sources | setup | key set|list|remove [source]",
	summary: "Search free model, material and HDRI libraries, download an asset with its licence and hashes, fetch its preview, and manage the API keys some libraries need",
	define:  defineAssets,
}

// assetsFlags are the flags each assets operation takes, besides -json.
var assetsFlags = map[string][]string{
	"search":     {"source", "type", "license", "include-nc-nd", "limit", "refresh"},
	"get":        {"o", "res", "format", "max-mb", "include-nc-nd", "refresh"},
	"thumb":      {"o", "refresh"},
	"sources":    {},
	"setup":      {},
	"key set":    {"open", "no-open"},
	"key list":   {},
	"key remove": {},
}

// needsKey tells a person, or an agent relaying to one, how to give kiln a source's key.
type needsKey struct {
	Source  string `json:"source"`
	KeyPage string `json:"keyPage"`
	Command string `json:"command"`
	Adds    string `json:"adds"`
}

func needsKeyOf(source string) needsKey {
	ks := assets.Lookup(source).About().Key
	return needsKey{Source: source, KeyPage: ks.Page, Command: "kiln assets key set " + source, Adds: ks.Adds}
}

type assetsSearchResult struct {
	result
	Assets   []assets.Asset `json:"assets"`
	Warnings []string       `json:"warnings,omitempty"`
	NeedsKey []needsKey     `json:"needsKey,omitempty"`
}

type assetsGetResult struct {
	result
	Asset *assets.Asset `json:"asset,omitempty"`
	Dir   string        `json:"dir,omitempty"`
	// Verified is set when the files were already there and matched the sidecar, so nothing was downloaded.
	Verified bool                `json:"verified"`
	Model    string              `json:"model,omitempty"`
	Material string              `json:"material,omitempty"`
	HDR      string              `json:"hdr,omitempty"`
	Sky      *assetSky           `json:"sky,omitempty"`
	Sidecar  string              `json:"sidecar,omitempty"`
	Files    []assets.FileRecord `json:"files,omitempty"`
	// Credits are the NSGo Game import sidecars that credit each file, which go tool game release requires.
	Credits  []string   `json:"credits,omitempty"`
	Warnings []string   `json:"warnings,omitempty"`
	NeedsKey []needsKey `json:"needsKey,omitempty"`
}

// assetSky is the environment.sky entry that lights a scene with a downloaded HDRI.
type assetSky struct {
	Kind string `json:"kind"`
	HDR  string `json:"hdr"`
}

type assetsThumbResult struct {
	result
	Asset    *assets.Asset `json:"asset,omitempty"`
	File     string        `json:"file,omitempty"`
	NeedsKey []needsKey    `json:"needsKey,omitempty"`
}

func defineAssets(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		source, typ, license, out, res, format string
		limit                                  int
		maxMB                                  int64
		restricted, refresh, asJSON            bool
		openPage, noOpen                       bool
	)
	fs.StringVar(&source, "source", "all", "search `source`: "+strings.Join(assets.SourceNames(), ", ")+", or all: every source that needs no key and those whose key is set")
	fs.StringVar(&typ, "type", "", "search only this asset `type`: model, material or hdri")
	fs.StringVar(&license, "license", "", "search only these comma-separated licence `families`: cc0, public-domain, cc-by, cc-by-sa, cc-by-nd, cc-by-nc, cc-by-nc-sa, cc-by-nc-nd (default the first four)")
	fs.BoolVar(&restricted, "include-nc-nd", false, "also search and download NonCommercial and NoDerivatives licences, which forbid commercial use or modified copies")
	fs.IntVar(&limit, "limit", 10, "search results `N` to list, 1-100")
	fs.BoolVar(&refresh, "refresh", false, "ignore cached search and metadata responses (cached for 24 hours under <user cache dir>/kiln/assets)")
	fs.StringVar(&out, "o", "", "get: asset `dir` (default assets/<source>-<id>); thumb: PNG file (default out/<source>-<id>.png)")
	fs.StringVar(&res, "res", "1k", "texture and HDRI `resolution`: 1k, 2k or 4k")
	fs.StringVar(&format, "format", "glb", "model `format`: glb converts the download through kiln's model loader, gltf keeps the source's own files")
	fs.Int64Var(&maxMB, "max-mb", assets.DefaultMaxBytes>>20, "largest download in `MiB`, also for what archives expand to")
	fs.BoolVar(&openPage, "open", false, "key set: open the key page in the browser without asking")
	fs.BoolVar(&noOpen, "no-open", false, "key set: never offer to open the key page")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return usagef("assets takes an operation: search, get, thumb, sources, setup or key")
		}
		op, rest := args[0], args[1:]
		if op == "key" {
			if len(rest) == 0 {
				return usagef("assets key takes set, list or remove")
			}
			op, rest = "key "+rest[0], rest[1:]
		}
		allowed, ok := assetsFlags[op]
		if !ok {
			return usagef("unknown assets operation %q: want search, get, thumb, sources, setup or key set|list|remove", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return usagef("assets %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if openPage && noOpen {
			return usagef("-open and -no-open are mutually exclusive")
		}
		x := a.assetsEnv(refresh)
		ctx := context.Background()
		switch op {
		case "search":
			if len(rest) == 0 {
				return usagef("assets search takes the words to look for")
			}
			if limit < 1 || limit > 100 {
				return usagef("-limit must be between 1 and 100, got %d", limit)
			}
			t, err := assets.ParseType(typ)
			if err != nil {
				return usagef("-%v", err)
			}
			lics, err := assets.ParseLicenses(license)
			if err != nil {
				return usagef("-license: %v", err)
			}
			var srcs []assets.Source
			if source == "all" {
				srcs = assets.Sources()
			} else if s := assets.Lookup(source); s != nil {
				srcs = []assets.Source{s}
			} else {
				return usagef("-source must be %s or all, got %q", strings.Join(assets.SourceNames(), ", "), source)
			}
			var words []string
			for _, w := range rest {
				words = append(words, strings.Fields(w)...)
			}
			q := assets.Query{Words: words, Type: t, Licenses: lics, Restricted: restricted, Limit: limit}
			for _, l := range lics {
				q.Restricted = q.Restricted || assets.RestrictedFamily(l)
			}
			return a.assetsSearch(ctx, x, srcs, q, asJSON)
		case "get", "thumb":
			if len(rest) != 1 {
				return usagef("assets %s takes one <source>:<id>, got %d arguments", op, len(rest))
			}
			src, id, err := assets.ParseRef(rest[0])
			if err != nil {
				return usagef("%v", err)
			}
			if op == "thumb" {
				return a.assetsThumb(ctx, x, src, id, out, asJSON)
			}
			res = strings.ToLower(res)
			if res != "1k" && res != "2k" && res != "4k" {
				return usagef("-res must be 1k, 2k or 4k, got %q", res)
			}
			if format != "glb" && format != "gltf" {
				return usagef("-format must be glb or gltf, got %q", format)
			}
			if maxMB < 1 {
				return usagef("-max-mb must be at least 1, got %d", maxMB)
			}
			if out == "" {
				out = filepath.Join("assets", assets.DirName(assets.Name(src), id))
			}
			return a.assetsGet(ctx, x, src, id, out, assets.Request{Res: res, Format: format}, restricted, maxMB<<20, asJSON)
		case "sources":
			if len(rest) != 0 {
				return usagef("assets sources takes no arguments")
			}
			return a.assetsSources(x, asJSON)
		}
		return a.assetsKeys(ctx, x, op, rest, openPage, noOpen, asJSON)
	}
}

// assetsEnv is what one kiln assets run works with.
type assetsEnv struct {
	client *assets.Client
	creds  *assets.Credentials
	term   *assetsTerm
}

func (a *app) assetsEnv(refresh bool) *assetsEnv {
	x := &assetsEnv{client: a.assetsClient, creds: a.assetsCreds, term: a.assetsTerm}
	if x.client == nil {
		x.client = assets.NewClient()
	}
	if x.creds == nil {
		x.creds = assets.DefaultCredentials()
	}
	if x.term == nil {
		x.term = defaultAssetsTerm(a.stdin)
	}
	x.client.Refresh = refresh
	if x.client.Key == nil {
		x.client.Key = x.creds.Key
	}
	return x
}

// keyMissing reports whether src needs a key for op (search or get) that is not set.
func (x *assetsEnv) keyMissing(src assets.Source, forSearch bool) bool {
	ks := src.About().Key
	if ks == nil || forSearch && ks.SearchFree {
		return false
	}
	return x.client.Key(assets.Name(src)) == ""
}

func (a *app) assetsSearch(ctx context.Context, x *assetsEnv, srcs []assets.Source, q assets.Query, asJSON bool) error {
	doc := assetsSearchResult{result: result{Version: jsonVersion, Command: "assets"}, Assets: []assets.Asset{}}
	if q.Restricted {
		doc.Warnings = append(doc.Warnings, "including NonCommercial and NoDerivatives licences: check each result's terms before use")
	}
	var use []assets.Source
	for _, s := range srcs {
		if x.keyMissing(s, true) && !a.offerKey(ctx, x, s, asJSON) {
			doc.NeedsKey = append(doc.NeedsKey, needsKeyOf(assets.Name(s)))
			continue
		}
		use = append(use, s)
	}
	if len(use) == 0 {
		doc.Error = "every chosen source needs an API key; see needsKey"
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.finish(asJSON, &doc, &doc.result)
	}
	found, err := assets.Search(ctx, x.client, use, q)
	doc.Warnings = append(doc.Warnings, found.Warnings...)
	for _, n := range found.NeedsKey {
		doc.NeedsKey = append(doc.NeedsKey, needsKeyOf(n))
	}
	if !asJSON {
		for _, w := range doc.Warnings {
			fmt.Fprintf(a.stderr, "kiln assets: %s\n", w)
		}
		a.printNeedsKey(doc.NeedsKey, asJSON)
	}
	if err != nil {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	doc.Assets = append(doc.Assets, found.Assets...)
	if !asJSON {
		writeAssetList(a.stdout, doc.Assets)
	}
	return a.finish(asJSON, &doc, &doc.result)
}

// printNeedsKey tells a person at the terminal how to add the keys a run went without.
func (a *app) printNeedsKey(list []needsKey, asJSON bool) {
	if asJSON {
		return
	}
	for _, n := range list {
		fmt.Fprintf(a.stderr, "kiln assets: skipped %s, which needs an API key (%s): run %s\n", n.Source, n.Adds, n.Command)
	}
}

// writeAssetList writes search results as one line of facts and the page and preview links of each.
func writeAssetList(w io.Writer, list []assets.Asset) {
	if len(list) == 0 {
		fmt.Fprintln(w, "no matches")
		return
	}
	for _, as := range list {
		line := fmt.Sprintf("%s  %s  %s", as.Ref(), as.Type, as.License)
		if as.Author != "" {
			line += "  " + as.Author
		}
		if as.Polycount > 0 {
			line += fmt.Sprintf("  %d polys", as.Polycount)
		}
		fmt.Fprintf(w, "%s  %q\n  page   %s\n", line, as.Name, as.Page)
		if as.Thumbnail != "" {
			fmt.Fprintf(w, "  thumb  %s\n", as.Thumbnail)
		}
	}
}

func (a *app) assetsGet(ctx context.Context, x *assetsEnv, src assets.Source, id, dir string, r assets.Request, restricted bool, maxBytes int64, asJSON bool) error {
	doc := assetsGetResult{result: result{Version: jsonVersion, Command: "assets"}, Dir: dir}
	sc, err := assets.ReadSidecar(dir)
	if err != nil {
		return err
	}
	if sc != nil && (sc.Source != assets.Name(src) || sc.ID != id) {
		return fmt.Errorf("%s already holds %s:%s; choose another -o", dir, sc.Source, sc.ID)
	}
	if sc != nil && sc.Resolution == r.Res && (sc.Type != assets.Model || sc.Format == r.Format) {
		bad, err := sc.Verify(dir)
		if err != nil {
			return err
		}
		if len(bad) == 0 {
			doc.Verified = true
			return a.finishAssetGet(&doc, sc, asJSON)
		}
		doc.Warnings = append(doc.Warnings, "files changed or missing since the last get, downloading again: "+strings.Join(bad, ", "))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if x.keyMissing(src, false) && !a.offerKey(ctx, x, src, asJSON) {
		doc.NeedsKey = []needsKey{needsKeyOf(assets.Name(src))}
		doc.Error = (&assets.NeedsKeyError{Source: assets.Name(src)}).Error()
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.finish(asJSON, &doc, &doc.result)
	}
	st, err := assets.Stage(ctx, x.client, src, id, dir, r, restricted, maxBytes)
	if err != nil {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	if assets.Restricted(st.Asset.License) {
		doc.Warnings = append(doc.Warnings, st.Asset.License+": no commercial use or no modified copies, see "+st.Asset.Page)
	}
	if st.Asset.Type == assets.Model && r.Format == "glb" && st.Model != "" && !strings.EqualFold(filepath.Ext(st.Model), ".glb") {
		glb := assets.SafeName(id) + ".glb"
		// The loader's diagnostics name the staging directory, which is gone once the files move; the warning carries the message.
		if _, err := convertToGLB(filepath.Join(st.Dir, filepath.FromSlash(st.Model)), filepath.Join(st.Dir, glb)); err != nil {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("kept %s: converting it to .glb failed: %v", st.Model, err))
		} else {
			st.Model = glb
			st.Files = append(st.Files, glb)
		}
	}
	if st.Asset.Type == assets.Model && strings.EqualFold(filepath.Ext(st.Model), ".glb") {
		// Check the model loads, so a model kiln cannot read is flagged now rather than at import.
		if _, err := convertToGLB(filepath.Join(st.Dir, filepath.FromSlash(st.Model)), ""); err != nil {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("%s does not load in kiln: %v", st.Model, err))
		}
	}
	if st.Asset.Type == assets.Model && st.Model == "" {
		doc.Warnings = append(doc.Warnings, "the download holds no .glb, .gltf, .obj, .stl or .fbx model")
	}
	sc, err = st.Commit(dir, a.now())
	if err != nil {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	return a.finishAssetGet(&doc, sc, asJSON)
}

func (a *app) now() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

// finishAssetGet reports a committed or verified asset.
func (a *app) finishAssetGet(doc *assetsGetResult, sc *assets.Sidecar, asJSON bool) error {
	doc.Asset = &assets.Asset{Source: sc.Source, ID: sc.ID, Name: sc.Name, Type: sc.Type, License: sc.License, Author: sc.Author, Page: sc.Page, Attribution: sc.Attribution}
	join := func(rel string) string {
		if rel == "" {
			return ""
		}
		return filepath.Join(doc.Dir, filepath.FromSlash(rel))
	}
	doc.Model, doc.Material, doc.HDR = join(sc.Model), join(sc.Material), join(sc.HDR)
	doc.Sidecar = join(assets.SidecarName)
	doc.Files = sc.Files
	credits, err := sc.WriteCredits(doc.Dir)
	doc.Credits = credits
	if err != nil {
		doc.Warnings = append(doc.Warnings, "no credit for go tool game release: "+err.Error())
	}
	if doc.HDR != "" {
		var warning string
		if doc.Sky, warning = skyForHDRI(doc.HDR); warning != "" {
			doc.Warnings = append(doc.Warnings, warning)
		}
	}
	if !asJSON {
		for _, w := range doc.Warnings {
			fmt.Fprintf(a.stderr, "kiln assets: %s\n", w)
		}
		state := "downloaded"
		if doc.Verified {
			state = "verified"
		}
		fmt.Fprintf(a.stdout, "%s %s into %s (%d files)\n", state, sc.Source+":"+sc.ID, doc.Dir, len(sc.Files))
		for _, p := range []struct{ k, v string }{{"model", doc.Model}, {"material", doc.Material}, {"hdr", doc.HDR}} {
			if p.v != "" {
				fmt.Fprintf(a.stdout, "%-9s %s\n", p.k, p.v)
			}
		}
		fmt.Fprintf(a.stdout, "license   %s\ncredit    %s\n", sc.License, sc.Attribution)
		if len(doc.Credits) > 0 {
			fmt.Fprintf(a.stdout, "credited  %d files in .import.yaml sidecars\n", len(doc.Credits))
		}
		if doc.Sky != nil {
			fmt.Fprintf(a.stdout, "sky       environment:\n            sky:\n              kind: hdr\n              hdr: %s\n", doc.Sky.HDR)
		}
	}
	return a.finish(asJSON, doc, &doc.result)
}

// skyForHDRI returns the hdr sky that shows the downloaded panorama at path, or a warning saying why NSGo Game's hdr sky cannot read it. An OpenEXR panorama is decoded as the sky would decode it, since the sky rejects tiled, deep and multi-part files and PXR24, B44 and DWA compression.
func skyForHDRI(path string) (*assetSky, string) {
	if !sceneformat.IsSkyHDRPath(path) {
		return nil, "NSGo Game's hdr sky reads Radiance .hdr and OpenEXR .exr panoramas; this HDRI is " + filepath.Ext(path)
	}
	if strings.EqualFold(filepath.Ext(path), ".exr") {
		f, err := os.Open(path)
		if err != nil {
			return nil, err.Error()
		}
		defer f.Close()
		if _, err := render3d.DecodeEXR(f); err != nil {
			return nil, fmt.Sprintf("NSGo Game's hdr sky cannot read this OpenEXR panorama (%v); download the .hdr format instead", err)
		}
	}
	return &assetSky{Kind: "hdr", HDR: filepath.ToSlash(path)}, ""
}

// convertToGLB loads the model at src through the scene loader kiln import uses and writes it to dst as one .glb with its textures embedded; with dst "" it only loads it.
func convertToGLB(src, dst string) ([]diag.Diagnostic, error) {
	sc, ds, err := loadAssetScene(src)
	if err != nil || dst == "" {
		return ds, err
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		return ds, err
	}
	return ds, mediaexr.WriteFile(dst, data)
}

// loadAssetScene loads the model at src as the only object of a scene, through the scene loader kiln import uses.
func loadAssetScene(src string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	src, err := filepath.Abs(src)
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Dir(src)
	fsys, name, err := modelDirFS(src)
	if err != nil {
		return nil, nil, err
	}
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "_kiln_asset_probe.scene.yaml"), scenecore8.WrapModelYAML("Probe", "asset", name), scenecore2.LoadOptions{FS: fsys})
	if err != nil {
		return nil, ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, ds, errors.New(d.Message)
			}
		}
		return nil, ds, fmt.Errorf("%s did not load", filepath.Base(src))
	}
	return sc, ds, nil
}

func (a *app) assetsThumb(ctx context.Context, x *assetsEnv, src assets.Source, id, out string, asJSON bool) error {
	if out == "" {
		out = filepath.Join("out", assets.DirName(assets.Name(src), id)+".png")
	}
	if !strings.EqualFold(filepath.Ext(out), ".png") {
		return usagef("-o %q must end with .png", out)
	}
	doc := assetsThumbResult{result: result{Version: jsonVersion, Command: "assets"}}
	if x.keyMissing(src, true) && !a.offerKey(ctx, x, src, asJSON) {
		doc.NeedsKey = []needsKey{needsKeyOf(assets.Name(src))}
		doc.Error = (&assets.NeedsKeyError{Source: assets.Name(src)}).Error()
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.finish(asJSON, &doc, &doc.result)
	}
	as, err := src.Info(ctx, x.client, id)
	if err != nil {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	doc.Asset = as
	data, err := x.client.Thumbnail(ctx, as)
	if err != nil {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		doc.Error = fmt.Sprintf("%s: preview image: %v", as.Ref(), err)
		return a.finish(asJSON, &doc, &doc.result)
	}
	if err := writePNGFile(out, img); err != nil {
		return err
	}
	doc.File = out
	if !asJSON {
		fmt.Fprintln(a.stdout, out)
	}
	return a.finish(asJSON, &doc, &doc.result)
}
