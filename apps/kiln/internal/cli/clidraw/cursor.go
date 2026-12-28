package clidraw

import (
	"flag"
	"fmt"
	"go/token"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cursorset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// CursorCommand makes a mouse cursor set.
var CursorCommand = &cliassemble2.Command{
	Name:    "cursor",
	Args:    "[image.png | model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml]",
	Summary: "Make a PC game's mouse cursor set at several scales with hotspots, from built-in arrow, hand, grab, crosshair, attack, text, busy and resize shapes in one style, a PNG or a rendered model: PNGs with a JSON sidecar, Windows .cur and animated .ani files and an NSGo Go file of core.CustomCursor values",
	Define:  defineCursor,
}

// CursorResult is kiln cursor's -json document.
type CursorResult struct {
	clicore.JSONResult
	Input   string                    `json:"input,omitempty"`
	Source  string                    `json:"source"`
	OutDir  string                    `json:"outDir,omitempty"`
	Sidecar string                    `json:"sidecar,omitempty"`
	Go      string                    `json:"go,omitempty"`
	Preview string                    `json:"preview,omitempty"`
	Cursors []cursorset.SidecarCursor `json:"cursors,omitempty"`
	// PixelHash covers every image of every cursor, so two runs compare at a glance.
	PixelHash string `json:"pixelHash,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

func defineCursor(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir, preview, goPkg, style, fg, bg, outline, scalesStr, shapesStr, hotStr, name string
		size, frames, rate, renderSize                                                     int
		yaw, pitch, roll, fov                                                              float64
		studioPreset, device, target, assetRoot                                            string
		vars                                                                               clicore.ModelVars
		jsonOut                                                                            bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/cursors, or out/<name>-cursor for an image or model)")
	fs.StringVar(&preview, "preview", "", "also write a PNG contact `sheet` of every cursor at every scale with its hotspot marked")
	fs.StringVar(&goPkg, "go-package", "", "package `name` of the NSGo Go file (default from the output directory)")
	fs.StringVar(&shapesStr, "shapes", "", "comma-separated built-in `cursors` to draw (default all): "+strings.Join(cursorset.Names(), ", "))
	fs.StringVar(&style, "style", inputprompts.StyleFlat, "built-in cursor `style`: "+strings.Join(inputprompts.Styles, ", ")+" (3d adds a bevel and a shadow; for a model it adds a drop shadow)")
	fs.StringVar(&fg, "fg", fmt.Sprintf("%02x%02x%02x", cursorset.DefaultFG.R, cursorset.DefaultFG.G, cursorset.DefaultFG.B), "detail `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&bg, "bg-color", fmt.Sprintf("%02x%02x%02x", cursorset.DefaultBG.R, cursorset.DefaultBG.G, cursorset.DefaultBG.B), "body `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&outline, "outline", "", "border `colour`, also a model's silhouette outline (default -fg)")
	fs.IntVar(&size, "size", cursorset.DefaultSize, fmt.Sprintf("cursor edge at 1x in `pixels` (%d-%d)", cursorset.MinSize, cursorset.MaxSize))
	fs.StringVar(&scalesStr, "scales", "1,2,3", fmt.Sprintf("comma-separated rising integer `scales`, 1 among them, each at most %d pixels", cursorset.MaxPixels))
	fs.StringVar(&hotStr, "hotspot", "", "hotspot `x,y` in pixels at 1x (default the shape's point, such as the arrow tip or the crosshair centre, and 0,0 for an image or model); needs a single cursor")
	fs.StringVar(&name, "name", "", "cursor `name` for an image or model (default the file name)")
	fs.IntVar(&frames, "frames", cursorset.DefaultFrames, fmt.Sprintf("`frames` of the animated busy cursor (%d-%d)", cursorset.MinFrames, cursorset.MaxFrames))
	fs.IntVar(&rate, "rate", cursorset.DefaultRate, fmt.Sprintf("time each busy frame shows, in `jiffies` of 1/60 s (1-%d)", cursorset.MaxRate))
	fs.IntVar(&renderSize, "render-size", 256, "edge in `pixels` of a model's square render, scaled down to every scale (64-1024)")
	fs.Float64Var(&yaw, "yaw", 35, "model camera azimuth angle in `degrees` around world Y")
	fs.Float64Var(&pitch, "pitch", 20, "model camera elevation angle in `degrees` (-89 to 89)")
	fs.Float64Var(&roll, "roll", 0, "model camera roll angle in `degrees` around the view axis")
	fs.Float64Var(&fov, "fov", 35, "model camera vertical field of view in `degrees` (10-90)")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "model studio lighting `preset`: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) of a model to frame instead of the whole scene")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("cursor takes at most one image or model file, got %d arguments", len(args))
		}
		scales, err := cursorset.ParseScales(scalesStr)
		if err != nil {
			return clicore.Usagef("-scales: %v", err)
		}
		if goPkg != "" && (!token.IsIdentifier(goPkg) || goPkg == "_") {
			return clicore.Usagef("-go-package must be a Go package name, got %q", goPkg)
		}
		var hot *image.Point
		if hotStr != "" {
			p, err := cursorset.ParseHotspot(hotStr)
			if err != nil {
				return clicore.Usagef("-hotspot: %v", err)
			}
			hot = &p
		}
		opts := cursorset.Options{Style: strings.ToLower(style), Size: size, Scales: scales, Hotspot: hot, Frames: frames, Rate: rate}
		if opts.FG, err = inputprompts.ParseColor(fg); err != nil {
			return clicore.Usagef("-fg: %v", err)
		}
		if opts.BG, err = inputprompts.ParseColor(bg); err != nil {
			return clicore.Usagef("-bg-color: %v", err)
		}
		if outline != "" {
			c, err := inputprompts.ParseColor(outline)
			if err != nil {
				return clicore.Usagef("-outline: %v", err)
			}
			opts.Outline = &c
		}
		for s := range strings.SplitSeq(shapesStr, ",") {
			if s = strings.TrimSpace(s); s != "" {
				opts.Shapes = append(opts.Shapes, s)
			}
		}
		// An image or model takes the style and the geometry; its hotspot is checked against its own single cursor below.
		check := opts
		if len(args) == 1 {
			check.Hotspot, check.Shapes = nil, nil
		}
		if err := cursorset.Validate(check); err != nil {
			return clicore.Usagef("%v", err)
		}

		doc := CursorResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cursor", Diagnostics: []diag.Diagnostic{}},
			Source:     "builtin",
			GOARCH:     runtime.GOARCH,
		}
		var c *clicore.Common
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if c != nil && c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		var set *cursorset.Set
		if len(args) == 0 {
			if name != "" {
				return clicore.Usagef("-name names an image or model cursor; pass the file")
			}
			if outDir == "" {
				outDir = filepath.Join("out", "cursors")
			}
			if set, err = cursorset.Build(opts); err != nil {
				return clicore.Usagef("%v", err)
			}
		} else {
			input := args[0]
			doc.Input = input
			if shapesStr != "" {
				return clicore.Usagef("-shapes picks built-in cursors; drop it or the file")
			}
			if name == "" {
				name = clicore.SceneBase(input)
				if strings.EqualFold(filepath.Ext(name), ".png") {
					name = strings.TrimSuffix(name, filepath.Ext(name))
				}
				name = strings.ToLower(name)
			}
			if err := cursorset.CheckName(name); err != nil {
				return clicore.Usagef("-name: %v", err)
			}
			if outDir == "" {
				outDir = filepath.Join("out", name+"-cursor")
			}
			at := image.Point{}
			if hot != nil {
				at = *hot
			}
			if err := cursorset.CheckGeometry(size, scales, &at); err != nil {
				return clicore.Usagef("%v", err)
			}
			var src image.Image
			if strings.EqualFold(filepath.Ext(input), ".png") {
				doc.Source = "image"
				if src, err = climesh.DecodeImageFile(input); err != nil {
					return err
				}
			} else {
				doc.Source = "model"
				raw, ds, err := cursorModel(a, input, &c, opts, renderSize, yaw, pitch, roll, fov, studioPreset, device, target, assetRoot, vars, jsonOut)
				if err != nil {
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if diag.HasErrors(ds) {
					return finish()
				}
				if raw == nil {
					doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(input, nil, renderlookdev.Stats{}))
					return finish()
				}
				src = raw
			}
			if set, err = cursorset.FromImage(name, src, size, scales, at); err != nil {
				return clicore.Usagef("%v", err)
			}
			set.Style = opts.Style
		}

		pkg := goPkg
		if pkg == "" {
			pkg = cursorset.GoPackageName(outDir)
		}
		sc, err := set.Write(outDir, cursorset.WriteOptions{Source: doc.Source, GoPackage: pkg})
		if err != nil {
			return err
		}
		doc.OutDir, doc.Cursors = outDir, sc.Cursors
		doc.Sidecar, doc.Go = filepath.Join(outDir, cursorset.FileSidecar), filepath.Join(outDir, cursorset.FileGo)
		doc.PixelHash = renderanime.PixelHash(cursorStrip(set))
		if preview != "" {
			if err := climesh.WritePNGFile(preview, set.Preview()); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !jsonOut {
			fmt.Fprintf(a.Stdout, "%d cursor(s) at %v x %d px -> %s\n", len(set.Cursors), scales, size, outDir)
		}
		return finish()
	}
}

// cursorModel renders a model as kiln icon frames it, trimmed with a silhouette outline one pixel wide at 1x and, in the 3d style, a drop shadow; nil means nothing was visible.
func cursorModel(a *cliassemble2.App, input string, common **clicore.Common, o cursorset.Options, renderSize int, yaw, pitch, roll, fov float64, studioPreset, device, target, assetRoot string, vars clicore.ModelVars, jsonOut bool) (*image.RGBA, []diag.Diagnostic, error) {
	if renderSize < 64 || renderSize > 1024 {
		return nil, nil, clicore.Usagef("-render-size must be between 64 and 1024, got %d", renderSize)
	}
	for _, f := range []struct {
		name   string
		v      float64
		lo, hi float64
	}{{"-yaw", yaw, math.Inf(-1), math.Inf(1)}, {"-roll", roll, math.Inf(-1), math.Inf(1)}, {"-pitch", pitch, -89, 89}, {"-fov", fov, 10, 90}} {
		if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < f.lo || f.v > f.hi {
			return nil, nil, clicore.Usagef("%s must be finite and between %v and %v, got %v", f.name, f.lo, f.hi, f.v)
		}
	}
	preset, err := scenecore6.ParseStudioPreset(studioPreset)
	if err != nil {
		return nil, nil, clicore.Usagef("-studio-preset: %v", err)
	}
	parsedDevice, err := clicore.ParseDeviceFlag(device)
	if err != nil {
		return nil, nil, err
	}
	if err := clibakemaps.RequireModelVars(vars, input); err != nil {
		return nil, nil, err
	}
	c := &clicore.Common{
		AssetRoot: assetRoot,
		Size:      clicore.Size{W: renderSize, H: renderSize},
		Ss:        1,
		Fxaa:      "auto",
		FxaaMode:  rendercore.FXAAAuto,
		Device:    parsedDevice,
		Json:      jsonOut,
		Renders:   true,
		Vars:      vars,
	}
	*common = c
	raw, ds, _, err := a.RenderIconSubject(input, c, target, nil, nil, preset, 0, yaw, pitch, roll, fov, renderSize)
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if mediatexdelight.AlphaBounds(raw, 0).Empty() {
		return nil, ds, nil
	}
	line := o.FG
	if o.Outline != nil {
		line = *o.Outline
	}
	icon, _ := mediatexdelight.ComposeIcon(raw, mediatexdelight.IconOptions{
		Size:         renderSize,
		Trim:         true,
		Pad:          0.04,
		Outline:      max(1, int(math.Round(float64(renderSize)/float64(o.Size)))),
		OutlineColor: color.RGBA{line.R, line.G, line.B, 0xFF},
		DropShadow:   o.Style == inputprompts.Style3D,
		Rarity:       mediatexdelight.IconRarityNone,
	})
	return icon, ds, nil
}

// cursorStrip lays every image of the set side by side for one pixel hash.
func cursorStrip(s *cursorset.Set) *image.RGBA {
	w, h := 0, 0
	for _, c := range s.Cursors {
		for _, row := range c.Frames {
			for _, img := range row {
				w += img.Rect.Dx()
				h = max(h, img.Rect.Dy())
			}
		}
	}
	strip := image.NewRGBA(image.Rect(0, 0, w, h))
	x := 0
	for _, c := range s.Cursors {
		for _, row := range c.Frames {
			for _, img := range row {
				for y := range img.Rect.Dy() {
					copy(strip.Pix[strip.PixOffset(x, y):], img.Pix[img.PixOffset(0, y):img.PixOffset(img.Rect.Dx(), y)])
				}
				x += img.Rect.Dx()
			}
		}
	}
	return strip
}
