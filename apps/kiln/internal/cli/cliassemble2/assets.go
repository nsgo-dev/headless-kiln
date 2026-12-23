package cliassemble2

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

var AssetsCommand = &Command{
	Name:    "assets",
	Args:    "search <words...> | get <source>:<id> | thumb <source>:<id> | sources | setup | key set|list|remove [source]",
	Summary: "Search free model, material and HDRI libraries, download an asset with its licence and hashes, fetch its preview, and manage the API keys some libraries need",
	Define:  defineAssets,
}

func defineAssets(a *App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&res, "resolution", "1k", "texture and HDRI `resolution`: 1k, 2k or 4k")
	fs.StringVar(&format, "format", "glb", "model `format`: glb converts the download through kiln's model loader, gltf keeps the source's own files")
	fs.Int64Var(&maxMB, "max-mb", assets.DefaultMaxBytes>>20, "largest download in `MiB`, also for what archives expand to")
	fs.BoolVar(&openPage, "open", false, "key set: open the key page in the browser without asking")
	fs.BoolVar(&noOpen, "no-open", false, "key set: never offer to open the key page")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("assets takes an operation: search, get, thumb, sources, setup or key")
		}
		op, rest := args[0], args[1:]
		if op == "key" {
			if len(rest) == 0 {
				return clicore.Usagef("assets key takes set, list or remove")
			}
			op, rest = "key "+rest[0], rest[1:]
		}
		allowed, ok := climesh.AssetsFlags[op]
		if !ok {
			return clicore.Usagef("unknown assets operation %q: want search, get, thumb, sources, setup or key set|list|remove", op)
		}
		var wrong []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name != "json" && !slices.Contains(allowed, f.Name) {
				wrong = append(wrong, "-"+f.Name)
			}
		})
		if len(wrong) > 0 {
			return clicore.Usagef("assets %s does not take %s", op, strings.Join(wrong, ", "))
		}
		if openPage && noOpen {
			return clicore.Usagef("-open and -no-open are mutually exclusive")
		}
		x := a.assetsEnv(refresh)
		ctx := context.Background()
		switch op {
		case "search":
			if len(rest) == 0 {
				return clicore.Usagef("assets search takes the words to look for")
			}
			if limit < 1 || limit > 100 {
				return clicore.Usagef("-limit must be between 1 and 100, got %d", limit)
			}
			t, err := assets.ParseType(typ)
			if err != nil {
				return clicore.Usagef("-%v", err)
			}
			lics, err := assets.ParseLicenses(license)
			if err != nil {
				return clicore.Usagef("-license: %v", err)
			}
			var srcs []assets.Source
			if source == "all" {
				srcs = assets.Sources()
			} else if s := assets.Lookup(source); s != nil {
				srcs = []assets.Source{s}
			} else {
				return clicore.Usagef("-source must be %s or all, got %q", strings.Join(assets.SourceNames(), ", "), source)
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
				return clicore.Usagef("assets %s takes one <source>:<id>, got %d arguments", op, len(rest))
			}
			src, id, err := assets.ParseRef(rest[0])
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if op == "thumb" {
				return a.assetsThumb(ctx, x, src, id, out, asJSON)
			}
			res = strings.ToLower(res)
			if res != "1k" && res != "2k" && res != "4k" {
				return clicore.Usagef("-resolution must be 1k, 2k or 4k, got %q", res)
			}
			if format != "glb" && format != "gltf" {
				return clicore.Usagef("-format must be glb or gltf, got %q", format)
			}
			if maxMB < 1 {
				return clicore.Usagef("-max-mb must be at least 1, got %d", maxMB)
			}
			if out == "" {
				out = filepath.Join("assets", assets.DirName(assets.Name(src), id))
			}
			return a.assetsGet(ctx, x, src, id, out, assets.Request{Res: res, Format: format}, restricted, maxMB<<20, asJSON)
		case "sources":
			if len(rest) != 0 {
				return clicore.Usagef("assets sources takes no arguments")
			}
			return a.assetsSources(x, asJSON)
		}
		return a.assetsKeys(ctx, x, op, rest, openPage, noOpen, asJSON)
	}
}

func (a *App) assetsEnv(refresh bool) *climesh.AssetsEnv {
	x := &climesh.AssetsEnv{Client: a.AssetsClient, Creds: a.AssetsCreds, Term: a.AssetsTerm}
	if x.Client == nil {
		x.Client = assets.NewClient()
	}
	if x.Creds == nil {
		x.Creds = assets.DefaultCredentials()
	}
	if x.Term == nil {
		x.Term = climesh.DefaultAssetsTerm(a.Stdin)
	}
	x.Client.Refresh = refresh
	if x.Client.Key == nil {
		x.Client.Key = x.Creds.Key
	}
	return x
}

func (a *App) assetsSearch(ctx context.Context, x *climesh.AssetsEnv, srcs []assets.Source, q assets.Query, asJSON bool) error {
	doc := climesh.AssetsSearchResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}, Assets: []assets.Asset{}}
	if q.Restricted {
		doc.Warnings = append(doc.Warnings, "including NonCommercial and NoDerivatives licences: check each result's terms before use")
	}
	var use []assets.Source
	for _, s := range srcs {
		if x.KeyMissing(s, true) && !a.offerKey(ctx, x, s, asJSON) {
			doc.NeedsKey = append(doc.NeedsKey, climesh.NeedsKeyOf(assets.Name(s)))
			continue
		}
		use = append(use, s)
	}
	if len(use) == 0 {
		doc.Error = "every chosen source needs an API key; see needsKey"
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	found, err := assets.Search(ctx, x.Client, use, q)
	doc.Warnings = append(doc.Warnings, found.Warnings...)
	for _, n := range found.NeedsKey {
		doc.NeedsKey = append(doc.NeedsKey, climesh.NeedsKeyOf(n))
	}
	if !asJSON {
		for _, w := range doc.Warnings {
			fmt.Fprintf(a.Stderr, "kiln assets: %s\n", w)
		}
		a.printNeedsKey(doc.NeedsKey, asJSON)
	}
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	doc.Assets = append(doc.Assets, found.Assets...)
	if !asJSON {
		climesh.WriteAssetList(a.Stdout, doc.Assets)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// printNeedsKey tells a person at the terminal how to add the keys a run went without.
func (a *App) printNeedsKey(list []climesh.NeedsKey, asJSON bool) {
	if asJSON {
		return
	}
	for _, n := range list {
		fmt.Fprintf(a.Stderr, "kiln assets: skipped %s, which needs an API key (%s): run %s\n", n.Source, n.Adds, n.Command)
	}
}

func (a *App) assetsGet(ctx context.Context, x *climesh.AssetsEnv, src assets.Source, id, dir string, r assets.Request, restricted bool, maxBytes int64, asJSON bool) error {
	doc := climesh.AssetsGetResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}, Dir: dir}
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
	if x.KeyMissing(src, false) && !a.offerKey(ctx, x, src, asJSON) {
		doc.NeedsKey = []climesh.NeedsKey{climesh.NeedsKeyOf(assets.Name(src))}
		doc.Error = (&assets.NeedsKeyError{Source: assets.Name(src)}).Error()
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	st, err := assets.Stage(ctx, x.Client, src, id, dir, r, restricted, maxBytes)
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if assets.Restricted(st.Asset.License) {
		doc.Warnings = append(doc.Warnings, st.Asset.License+": no commercial use or no modified copies, see "+st.Asset.Page)
	}
	if st.Asset.Type == assets.Model && r.Format == "glb" && st.Model != "" && !strings.EqualFold(filepath.Ext(st.Model), ".glb") {
		glb := assets.SafeName(id) + ".glb"
		// The loader's diagnostics name the staging directory, which is gone once the files move; the warning carries the message.
		if _, err := climesh.ConvertToGLB(filepath.Join(st.Dir, filepath.FromSlash(st.Model)), filepath.Join(st.Dir, glb)); err != nil {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("kept %s: converting it to .glb failed: %v", st.Model, err))
		} else {
			st.Model = glb
			st.Files = append(st.Files, glb)
		}
	}
	if st.Asset.Type == assets.Model && strings.EqualFold(filepath.Ext(st.Model), ".glb") {
		// Check the model loads, so a model kiln cannot read is flagged now rather than at import.
		if _, err := climesh.ConvertToGLB(filepath.Join(st.Dir, filepath.FromSlash(st.Model)), ""); err != nil {
			doc.Warnings = append(doc.Warnings, fmt.Sprintf("%s does not load in kiln: %v", st.Model, err))
		}
	}
	if st.Asset.Type == assets.Model && st.Model == "" {
		doc.Warnings = append(doc.Warnings, "the download holds no .glb, .gltf, .obj, .stl or .fbx model")
	}
	sc, err = st.Commit(dir, a.now())
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	return a.finishAssetGet(&doc, sc, asJSON)
}

func (a *App) now() time.Time {
	if a.Clock != nil {
		return a.Clock()
	}
	return time.Now()
}

// finishAssetGet reports a committed or verified asset.
func (a *App) finishAssetGet(doc *climesh.AssetsGetResult, sc *assets.Sidecar, asJSON bool) error {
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
		if doc.Sky, warning = climesh.SkyForHDRI(doc.HDR); warning != "" {
			doc.Warnings = append(doc.Warnings, warning)
		}
	}
	if !asJSON {
		for _, w := range doc.Warnings {
			fmt.Fprintf(a.Stderr, "kiln assets: %s\n", w)
		}
		state := "downloaded"
		if doc.Verified {
			state = "verified"
		}
		fmt.Fprintf(a.Stdout, "%s %s into %s (%d files)\n", state, sc.Source+":"+sc.ID, doc.Dir, len(sc.Files))
		for _, p := range []struct{ k, v string }{{"model", doc.Model}, {"material", doc.Material}, {"hdr", doc.HDR}} {
			if p.v != "" {
				fmt.Fprintf(a.Stdout, "%-9s %s\n", p.k, p.v)
			}
		}
		fmt.Fprintf(a.Stdout, "license   %s\ncredit    %s\n", sc.License, sc.Attribution)
		if len(doc.Credits) > 0 {
			fmt.Fprintf(a.Stdout, "credited  %d files in .import.yaml sidecars\n", len(doc.Credits))
		}
		if doc.Sky != nil {
			fmt.Fprintf(a.Stdout, "sky       environment:\n            sky:\n              kind: hdr\n              hdr: %s\n", doc.Sky.HDR)
		}
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}

func (a *App) assetsThumb(ctx context.Context, x *climesh.AssetsEnv, src assets.Source, id, out string, asJSON bool) error {
	if out == "" {
		out = filepath.Join("out", assets.DirName(assets.Name(src), id)+".png")
	}
	if !strings.EqualFold(filepath.Ext(out), ".png") {
		return clicore.Usagef("-o %q must end with .png", out)
	}
	doc := climesh.AssetsThumbResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "assets"}}
	if x.KeyMissing(src, true) && !a.offerKey(ctx, x, src, asJSON) {
		doc.NeedsKey = []climesh.NeedsKey{climesh.NeedsKeyOf(assets.Name(src))}
		doc.Error = (&assets.NeedsKeyError{Source: assets.Name(src)}).Error()
		a.printNeedsKey(doc.NeedsKey, asJSON)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	as, err := src.Info(ctx, x.Client, id)
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	doc.Asset = as
	data, err := x.Client.Thumbnail(ctx, as)
	if err != nil {
		doc.Error = err.Error()
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		doc.Error = fmt.Sprintf("%s: preview image: %v", as.Ref(), err)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if err := climesh.WritePNGFile(out, img); err != nil {
		return err
	}
	doc.File = out
	if !asJSON {
		fmt.Fprintln(a.Stdout, out)
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
