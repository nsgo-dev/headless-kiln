package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// AppiconCommand renders an app's icon set for every platform NSGo's nsgo.yaml icon section names.
var AppiconCommand = &cliassemble2.Command{
	Name:    "appicon",
	Args:    "<model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>",
	Summary: "Render an app icon set from a model: the shared 1024 PNG, a macOS tile and .icns, watchOS, Windows, Linux, Android adaptive layers with monochrome and legacy bitmaps, Apple TV brand assets, and the nsgo.yaml icon section naming them",
	Define:  defineAppicon,
}

// AppiconResult is kiln appicon's -json document.
type AppiconResult struct {
	clicore.JSONResult
	Input      string              `json:"input"`
	OutDir     string              `json:"outDir,omitempty"`
	Files      []mediaappicon.File `json:"files,omitempty"`
	Yaml       string              `json:"yaml,omitempty"`
	Snippet    string              `json:"snippet,omitempty"`
	Preview    string              `json:"preview,omitempty"`
	Background string              `json:"background"`
	PixelHash  string              `json:"pixelHash,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

func defineAppicon(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir          string
		yamlOut         string
		preview         string
		bgSpec          string
		pad             float64
		outline         int
		outlineColorStr string
		shadow          bool
		renderSize      int
		yaw             float64
		pitch           float64
		roll            float64
		fov             float64
		studioPreset    string
		studioRotate    float64
		ss              int
		msaa            int
		device          string
		target          string
		isolateStr      string
		hideStr         string
		assetRoot       string
		vars            clicore.ModelVars
		jsonOut         bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/<name>-appicon)")
	fs.StringVar(&yamlOut, "yaml", "", "write the nsgo.yaml icon section to a .yaml `file`, with paths relative to its directory, instead of printing it")
	fs.StringVar(&preview, "preview", "", "also write a PNG contact `sheet` of every output, the Android safe zone and the circle, squircle, rounded square and teardrop masks")
	fs.StringVar(&bgSpec, "bg", "#f4f6f8,#d5dbe3", "background `spec`: none, a #rrggbb colour, #top,#bottom for a vertical gradient, or a PNG or JPEG image cropped to cover; layers a platform needs opaque take white under none")
	fs.Float64Var(&pad, "pad", 0, "fractional margin on each side between the subject and every output's safe area (0 to 0.45)")
	fs.IntVar(&outline, "outline", 0, fmt.Sprintf("silhouette ink outline thickness in `pixels` at 1024 (0-%d, 0 disables)", clicore.IconMaxOutline))
	fs.StringVar(&outlineColorStr, "outline-color", "#000000", "hex `#rrggbb` silhouette outline colour")
	fs.BoolVar(&shadow, "shadow", false, "add kiln icon's soft offset drop shadow behind the subject (never on the monochrome layer)")
	fs.IntVar(&renderSize, "render-size", mediaappicon.MasterSize, "edge in `pixels` of the square render every output is scaled from (256-4096)")
	fs.Float64Var(&yaw, "yaw", 35, "camera azimuth angle in `degrees` around world Y")
	fs.Float64Var(&pitch, "pitch", 20, "camera elevation angle in `degrees` (-89 to 89)")
	fs.Float64Var(&roll, "roll", 0, "camera roll angle in `degrees` around the view axis")
	fs.Float64Var(&fov, "fov", 35, "vertical field of view in `degrees` (10-90)")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "studio lighting `preset`: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 0 (4 for a model file, the scene's own for a scene), 1 or 4")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("appicon takes one model or scene file, got %d arguments", len(args))
		}
		if renderSize < 256 || renderSize > clicore.IconMaxSize {
			return clicore.Usagef("-render-size must be between 256 and %d, got %d", clicore.IconMaxSize, renderSize)
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if renderSize*ss > clicore.MaxEdge {
			return clicore.Usagef("-render-size %d with -ss %d renders at %dx%d, larger than %dx%d", renderSize, ss, renderSize*ss, renderSize*ss, clicore.MaxEdge, clicore.MaxEdge)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		for _, f := range []struct {
			name   string
			v      float64
			lo, hi float64
		}{{"-yaw", yaw, math.Inf(-1), math.Inf(1)}, {"-roll", roll, math.Inf(-1), math.Inf(1)}, {"-pitch", pitch, -89, 89}, {"-fov", fov, 10, 90}, {"-pad", pad, 0, 0.45}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < f.lo || f.v > f.hi {
				return clicore.Usagef("%s must be finite and between %v and %v, got %v", f.name, f.lo, f.hi, f.v)
			}
		}
		if outline < 0 || outline > clicore.IconMaxOutline {
			return clicore.Usagef("-outline must be between 0 and %d, got %d", clicore.IconMaxOutline, outline)
		}
		outlineCol, err := climesh.ParseNamedHexColor("-outline-color", outlineColorStr)
		if err != nil {
			return err
		}
		bg, err := mediaappicon.ParseBackground(bgSpec)
		if err != nil {
			return clicore.Usagef("-bg: %v", err)
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return clicore.Usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		inputPath := args[0]
		if err := clibakemaps.RequireModelVars(vars, inputPath); err != nil {
			return err
		}
		if outDir == "" {
			outDir = filepath.Join("out", clicore.SceneBase(inputPath)+"-appicon")
		}

		c := &clicore.Common{
			AssetRoot: assetRoot,
			Size:      clicore.Size{W: renderSize, H: renderSize},
			Ss:        ss,
			Msaa:      msaa,
			Fxaa:      "auto",
			FxaaMode:  rendercore.FXAAAuto,
			Device:    parsedDevice,
			Json:      jsonOut,
			Renders:   true,
			Vars:      vars,
		}
		doc := AppiconResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "appicon", Diagnostics: []diag.Diagnostic{}},
			Input:      inputPath,
			Background: string(bg.Kind),
			GOARCH:     runtime.GOARCH,
		}
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		raw, ds, _, err := a.RenderIconSubject(inputPath, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, renderSize)
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) {
			return finish()
		}
		item, silhouette := mediaappicon.Compose(raw, mediatexdelight.IconOptions{
			Size:         renderSize,
			Outline:      int(math.Round(float64(outline) * float64(renderSize) / mediaappicon.MasterSize)),
			OutlineColor: outlineCol,
			DropShadow:   shadow,
		})
		set, err := mediaappicon.Build(item, silhouette, mediaappicon.Options{Pad: pad, Background: bg})
		if errors.Is(err, mediaappicon.ErrEmpty) {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(inputPath, nil, renderlookdev.Stats{}))
			return finish()
		}
		if err != nil {
			return err
		}
		files, err := set.Write(outDir)
		if err != nil {
			return err
		}
		doc.OutDir = outDir
		doc.Files = files
		doc.PixelHash = renderanime.PixelHash(set.PNG)

		prefix := outDir
		if yamlOut != "" {
			abs, err := filepath.Abs(outDir)
			if err != nil {
				return err
			}
			yamlDir, err := filepath.Abs(filepath.Dir(yamlOut))
			if err != nil {
				return err
			}
			if prefix, err = filepath.Rel(yamlDir, abs); err != nil {
				return err
			}
		}
		snippet, err := mediaappicon.Snippet(files, prefix)
		if err != nil {
			return err
		}
		doc.Snippet = string(snippet)
		if yamlOut != "" {
			if err := mediaexr.WriteFileAtomic(yamlOut, func(w io.Writer) error {
				_, err := w.Write(snippet)
				return err
			}); err != nil {
				return err
			}
			doc.Yaml = yamlOut
		}
		if preview != "" {
			if err := climesh.WritePNGFile(preview, mediaappicon.PreviewSheet(set)); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !jsonOut {
			if yamlOut == "" {
				fmt.Fprint(a.Stdout, doc.Snippet)
			} else {
				fmt.Fprintln(a.Stdout, yamlOut)
			}
		}
		return finish()
	}
}
