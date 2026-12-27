package climesh

import (
	"fmt"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/assets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// assetsFlags are the flags each assets operation takes, besides -json.
var AssetsFlags = map[string][]string{
	"search":     {"source", "type", "license", "include-nc-nd", "limit", "refresh"},
	"get":        {"o", "resolution", "format", "max-mb", "include-nc-nd", "refresh"},
	"thumb":      {"o", "refresh"},
	"sources":    {},
	"setup":      {},
	"key set":    {"open", "no-open"},
	"key list":   {},
	"key remove": {},
}

// needsKey tells a person, or an agent relaying to one, how to give kiln a source's key.
type NeedsKey struct {
	Source  string `json:"source"`
	KeyPage string `json:"keyPage"`
	Command string `json:"command"`
	Adds    string `json:"adds"`
}

func NeedsKeyOf(source string) NeedsKey {
	ks := assets.Lookup(source).About().Key
	return NeedsKey{Source: source, KeyPage: ks.Page, Command: "kiln assets key set " + source, Adds: ks.Adds}
}

type AssetsSearchResult struct {
	clicore.JSONResult
	Assets   []assets.Asset `json:"assets"`
	Warnings []string       `json:"warnings,omitempty"`
	NeedsKey []NeedsKey     `json:"needsKey,omitempty"`
}

type AssetsGetResult struct {
	clicore.JSONResult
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
	NeedsKey []NeedsKey `json:"needsKey,omitempty"`
}

// assetSky is the environment.sky entry that lights a scene with a downloaded HDRI.
type assetSky struct {
	Kind string `json:"kind"`
	HDR  string `json:"hdr"`
}

type AssetsThumbResult struct {
	clicore.JSONResult
	Asset    *assets.Asset `json:"asset,omitempty"`
	File     string        `json:"file,omitempty"`
	NeedsKey []NeedsKey    `json:"needsKey,omitempty"`
}

// assetsEnv is what one kiln assets run works with.
type AssetsEnv struct {
	Client *assets.Client `json:"-" yaml:"-" xml:"-"`
	Creds  *assets.Credentials
	Term   *AssetsTerm `json:"-" yaml:"-" xml:"-"`
}

// keyMissing reports whether src needs a key for op (search or get) that is not set.
func (x *AssetsEnv) KeyMissing(src assets.Source, forSearch bool) bool {
	ks := src.About().Key
	if ks == nil || forSearch && ks.SearchFree {
		return false
	}
	return x.Client.Key(assets.Name(src)) == ""
}

// writeAssetList writes search results as one line of facts and the page and preview links of each.
func WriteAssetList(w io.Writer, list []assets.Asset) {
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

// skyForHDRI returns the hdr sky that shows the downloaded panorama at path, or a warning saying why NSGo Game's hdr sky cannot read it. An OpenEXR panorama is decoded as the sky would decode it, since the sky rejects tiled, deep and multi-part files and PXR24, B44 and DWA compression.
func SkyForHDRI(path string) (*assetSky, string) {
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
func ConvertToGLB(src, dst string) ([]diag.Diagnostic, error) {
	sc, ds, err := LoadAssetScene(src)
	if err != nil || dst == "" {
		return ds, err
	}
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, scenefbx.ModelAnimations(sc.Built))
	if err != nil {
		return ds, err
	}
	return ds, mediaexr.WriteFile(dst, data)
}

// loadAssetScene loads the model at src as the only object of a scene, through the scene loader kiln import uses, for a caller that converts it to glTF or checks it: the nodes of an .obj or .stl are named as partNamesFS names them.
func LoadAssetScene(src string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	// The loader below would name the probe scene that wraps a missing model.
	if _, err := os.Stat(src); err != nil {
		return nil, nil, err
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Dir(src)
	fsys, name, err := ModelDirFS(src)
	if err != nil {
		return nil, nil, err
	}
	load := func(fsys fs.FS, name string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
		return sceneclothedit1.LoadWrappedModel(filepath.Join(dir, "_kiln_asset_probe.scene.yaml"), src, scenecore8.WrapModelYAML("Probe", "asset", name), scenecore2.LoadOptions{FS: fsys})
	}
	if partFS, partName, ok := partNamesFS(fsys, name); ok {
		// A file that does not load is loaded again as it is, so the errors name it.
		if sc, ds, err := load(partFS, partName); err == nil {
			return sc, ds, nil
		}
	}
	return load(fsys, name)
}
