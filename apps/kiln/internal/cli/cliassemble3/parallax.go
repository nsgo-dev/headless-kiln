package cliassemble3

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/parallax"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
)

var ParallaxCommand = &cliassemble2.Command{
	Name:    "parallax",
	Args:    "[<model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>]",
	Summary: "Build 2D parallax background layers for side-scrollers from a 3D scene's depth bands or a painted backdrop and a depth image, with scroll factors, haze, wrapping tiles, Godot, Unity, Unreal and NSGo Game setups and a scrolling preview",
	Define:  defineParallax,
}

func defineParallax(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		layers       int
		bandsStr     string
		spacing      string
		split        string
		view         string
		projection   string
		fov          float64
		distance     float64
		plane        float64
		sz           = clicore.Size{W: 1024, H: 512}
		tile         string
		overlap      float64
		haze         float64
		hazeColor    string
		previewSteps int
		resPath      string
		ppu          float64
		imagePath    string
		depthPath    string
		invertDepth  bool
		near, far    float64
		bleed        int
		ss, msaa     int
		device       string
		assetRoot    string
		vars         clicore.ModelVars
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output `directory` (default out/<name>-parallax)")
	fs.IntVar(&layers, "layers", 4, "`N` depth bands, one layer each (1-16)")
	fs.StringVar(&bandsStr, "bands", "", "comma-separated camera `distances` between bands, nearest first, instead of -layers and -spacing; the outer edges stay the nearest and farthest depth")
	fs.StringVar(&spacing, "spacing", parallax.SpacingInverse, "band `spacing`: inverse (even steps of scroll factor) or linear (even steps of depth)")
	fs.StringVar(&split, "split", "", "how scene geometry joins a band, by `mode`: object (each object whole, in the band of its bounds' centre) or depth (the camera's clip planes cut geometry at band edges, for terrain and other meshes that span bands); by default object for a scene.yaml and depth for a model file")
	fs.StringVar(&view, "view", "front", "`side` the camera looks from: front, back, left or right")
	fs.StringVar(&projection, "projection", "perspective", "camera `projection`: perspective or ortho; scroll factors assume a panning perspective camera at the same place either way")
	fs.Float64Var(&fov, "fov", 30, "vertical field of view in `degrees` for -projection perspective")
	fs.Float64Var(&distance, "distance", 0, "camera `distance` from the scene's centre (0 fits every object's height at its own distance)")
	fs.Float64Var(&plane, "plane", 0, "camera `distance` of the gameplay plane, which scrolls at factor 1 (0 is the nearest geometry, or for -image the nearest pixel)")
	fs.Var(&sz, "size", "layer size `N|WxH` in pixels")
	fs.StringVar(&tile, "tile", clicore.ParallaxTileBlend, "horizontal wrap `mode`: blend (crossfade an overlap strip across the seam so each layer repeats every W pixels) or none")
	fs.Float64Var(&overlap, "overlap", 0.125, "-tile blend overlap as a `fraction` of the width in (0, 0.45]")
	fs.Float64Var(&haze, "haze", 0.5, "atmospheric tint `amount` of the farthest layer in [0, 1]; nearer layers get less, by exponential extinction")
	fs.StringVar(&hazeColor, "haze-color", "#b4c8dc", "haze and preview background `colour` as #rrggbb")
	fs.IntVar(&previewSteps, "preview-steps", 4, "`count` of camera positions in preview.png, panning one layer width (0 skips it)")
	fs.StringVar(&resPath, "res-path", "", "Godot `directory` holding the layer PNGs, as parallax.tscn references them (default res://<output directory name>)")
	fs.Float64Var(&ppu, "ppu", 100, "Unity pixels per `unit` for parallax-unity.json")
	fs.StringVar(&imagePath, "image", "", "painted backdrop `PNG` to slice instead of rendering a scene; needs -depth")
	fs.StringVar(&depthPath, "depth", "", "depth or layer mask `image` for -image, brighter nearer, resampled to the backdrop's size")
	fs.BoolVar(&invertDepth, "invert-depth", false, "read -depth as brighter farther")
	fs.Float64Var(&near, "near", 10, "camera `distance` -depth white maps to")
	fs.Float64Var(&far, "far", 100, "camera `distance` -depth black maps to")
	fs.IntVar(&bleed, "bleed", 16, "for -image, `pixels` each layer extends its colours under nearer layers, so scrolling uncovers no holes; the farthest layer fills them all")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		imageMode := imagePath != ""
		switch {
		case imageMode && len(args) != 0:
			return clicore.Usagef("parallax takes a scene or -image, not both")
		case imageMode && depthPath == "":
			return clicore.Usagef("-image needs -depth")
		case !imageMode && len(args) != 1:
			return clicore.Usagef("parallax takes one scene or model file, or -image and -depth, got %d arguments", len(args))
		case !imageMode && depthPath != "":
			return clicore.Usagef("-depth is only used with -image")
		}
		if sz.W < 16 || sz.H < 16 || sz.W > clicore.MaxEdge || sz.H > clicore.MaxEdge {
			return clicore.Usagef("-size must be between 16 and %d on each side, got %s", clicore.MaxEdge, sz.String())
		}
		if layers < 1 || layers > 16 {
			return clicore.Usagef("-layers must be between 1 and 16, got %d", layers)
		}
		var innerEdges []float64
		if strings.TrimSpace(bandsStr) != "" {
			if set["layers"] || set["spacing"] {
				return clicore.Usagef("-bands replaces -layers and -spacing")
			}
			for _, f := range strings.Split(bandsStr, ",") {
				v, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
				if err != nil || !(v > 0) || math.IsInf(v, 0) {
					return clicore.Usagef("-bands takes positive distances, got %q", f)
				}
				innerEdges = append(innerEdges, v)
			}
			if !slices.IsSorted(innerEdges) || len(slices.Compact(slices.Clone(innerEdges))) != len(innerEdges) || len(innerEdges) > 15 {
				return clicore.Usagef("-bands must be at most 15 increasing distances, got %q", bandsStr)
			}
		}
		spacing = strings.ToLower(strings.TrimSpace(spacing))
		if spacing != parallax.SpacingInverse && spacing != parallax.SpacingLinear {
			return clicore.Usagef("-spacing must be inverse or linear, got %q", spacing)
		}
		split = strings.ToLower(strings.TrimSpace(split))
		if split == "" && !set["split"] {
			split = clicore.ParallaxSplitObject
			if !imageMode && clispatial.IsModelFile(args[0]) {
				split = clicore.ParallaxSplitDepth
			}
		}
		if split != clicore.ParallaxSplitObject && split != clicore.ParallaxSplitDepth {
			return clicore.Usagef("-split must be object or depth, got %q", split)
		}
		tile = strings.ToLower(strings.TrimSpace(tile))
		if tile != clicore.ParallaxTileBlend && tile != clicore.ParallaxTileNone {
			return clicore.Usagef("-tile must be blend or none, got %q", tile)
		}
		if math.IsNaN(overlap) || overlap <= 0 || overlap > 0.45 {
			return clicore.Usagef("-overlap must be in (0, 0.45], got %v", overlap)
		}
		if math.IsNaN(haze) || haze < 0 || haze > 1 {
			return clicore.Usagef("-haze must be between 0 and 1, got %v", haze)
		}
		hazeRGB, err := climesh.ParseNamedHexColor("-haze-color", hazeColor)
		if err != nil {
			return err
		}
		if previewSteps < 0 || previewSteps > 16 {
			return clicore.Usagef("-preview-steps must be between 0 and 16, got %d", previewSteps)
		}
		if math.IsNaN(plane) || plane < 0 || math.IsInf(plane, 0) {
			return clicore.Usagef("-plane must be a distance of at least 0, got %v", plane)
		}
		if math.IsNaN(ppu) || ppu <= 0 || math.IsInf(ppu, 0) {
			return clicore.Usagef("-ppu must be above 0, got %v", ppu)
		}
		if bleed < 0 {
			return clicore.Usagef("-bleed must be at least 0, got %d", bleed)
		}

		t0 := time.Now()
		input := imagePath
		if !imageMode {
			input = args[0]
		}
		stem := clicore.SceneBase(input)
		if imageMode {
			stem = strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
		}
		if out == "" {
			out = filepath.Join("out", stem+"-parallax")
		}
		if resPath == "" {
			resPath = "res://" + filepath.Base(filepath.Clean(out))
		}
		mode := "scene"
		if imageMode {
			mode = "image"
		}
		doc := clicore.ParallaxResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "parallax", Diagnostics: []diag.Diagnostic{}},
			Input:      input,
			Mode:       mode,
			OutDir:     out,
			GOARCH:     runtime.GOARCH,
		}
		manifest := parallax.Manifest{
			Version:       parallax.ManifestVersion,
			Source:        filepath.Base(input),
			Mode:          mode,
			Spacing:       spacing,
			Tile:          tile,
			HazeColor:     fmt.Sprintf("#%02x%02x%02x", hazeRGB.R, hazeRGB.G, hazeRGB.B),
			HazeMax:       haze,
			ScrollFormula: parallax.ScrollFormula,
		}
		if len(innerEdges) > 0 {
			manifest.Spacing = "explicit"
			layers = len(innerEdges) + 1
		}
		// Scene layers render overlap columns wider and fold them back; an image gives up overlap columns of its own width.
		overlapPx := 0
		if tile == clicore.ParallaxTileBlend {
			overlapPx = max(1, int(math.Round(overlap*float64(sz.W))))
		}

		var lays []clicore.ParallaxLayerImage
		var planeDepth float64
		if imageMode {
			if set["size"] || set["split"] || set["view"] || set["projection"] || set["fov"] || set["distance"] {
				return clicore.Usagef("-image takes its size from the backdrop and has no camera: drop -size, -split, -view, -projection, -fov and -distance")
			}
			if math.IsNaN(near) || math.IsNaN(far) || !(near > 0) || !(far > near) || math.IsInf(far, 0) {
				return clicore.Usagef("-near and -far must satisfy 0 < near < far, got %v and %v", near, far)
			}
			lays, planeDepth, err = clicore.SliceParallaxImage(imagePath, depthPath, invertDepth, near, far, layers, spacing, innerEdges, bleed)
			if err != nil {
				return err
			}
			sz = clicore.Size{W: lays[0].Img.Rect.Dx(), H: lays[0].Img.Rect.Dy()}
			if overlapPx > 0 {
				overlapPx = max(1, int(math.Round(overlap*float64(sz.W))))
				sz.W -= overlapPx
			}
		} else {
			if set["image"] || set["invert-depth"] || set["near"] || set["far"] || set["bleed"] {
				return clicore.Usagef("-invert-depth, -near, -far and -bleed are only used with -image")
			}
			if ss < 1 || ss > clicore.MaxSS {
				return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
			}
			if msaa != 1 && msaa != 4 {
				return clicore.Usagef("-msaa must be 1 or 4, got %d", msaa)
			}
			if math.IsNaN(fov) || fov < 1 || fov > 120 {
				return clicore.Usagef("-fov must be between 1 and 120 degrees, got %v", fov)
			}
			if math.IsNaN(distance) || distance < 0 || math.IsInf(distance, 0) {
				return clicore.Usagef("-distance must be at least 0, got %v", distance)
			}
			projection = strings.ToLower(strings.TrimSpace(projection))
			if projection == "orthographic" {
				projection = "ortho"
			}
			if projection != "perspective" && projection != "ortho" {
				return clicore.Usagef("-projection must be perspective or ortho, got %q", projection)
			}
			dir, ok := clicore.ParallaxViewDir(view)
			if !ok {
				return clicore.Usagef("-view must be front, back, left or right, got %q", view)
			}
			parsedDevice, err := clicore.ParseDeviceFlag(device)
			if err != nil {
				return err
			}
			if err := clibakemaps.RequireModelVars(vars, input); err != nil {
				return err
			}
			c := &clicore.Common{
				AssetRoot: assetRoot,
				Size:      clicore.Size{W: sz.W + overlapPx, H: sz.H},
				Ss:        ss,
				Msaa:      msaa,
				Fxaa:      "off",
				FxaaMode:  rendercore.FXAAOff,
				Device:    parsedDevice,
				Json:      asJSON,
				Renders:   true,
				Vars:      vars,
			}
			in, err := cliassemble2.LoadRenderInputs(input, c)
			if err != nil {
				return err
			}
			doc.BuildCache = in.BuildCache
			doc.Diagnostics = append(doc.Diagnostics, in.Ds...)
			if diag.HasErrors(doc.Diagnostics) {
				diag.Sort(doc.Diagnostics)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			rig, ok := clicore.ParallaxCamera(in.Sc.Built, dir, projection == "ortho", float32(fov), float32(distance), sz.W, c.Size.W, sz.H)
			if !ok {
				doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(input, nil, renderlookdev.Stats{}))
				diag.Sort(doc.Diagnostics)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			bands, err := clicore.ParallaxBands(rig.Near, rig.Far, layers, spacing, innerEdges)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			lays, err = a.RenderParallaxBands(in.Sc.Built, rig, bands, split, c)
			if err != nil {
				return err
			}
			if c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			planeDepth = rig.Near
			manifest.Projection = projection
			manifest.View = view
			manifest.Split = split
		}
		if plane > 0 {
			planeDepth = plane
		}

		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		manifest.Width, manifest.Height = sz.W, sz.H
		manifest.PlaneDepth = parallax.Round6(planeDepth)
		manifest.Overlap = overlapPx
		nearMean, farMean := lays[0].MeanDepth, lays[len(lays)-1].MeanDepth
		finals := make([]*image.RGBA, len(lays))
		factors := make([]float64, len(lays))
		for i, l := range lays {
			t := 0.0
			if farMean > nearMean {
				t = (l.MeanDepth - nearMean) / (farMean - nearMean)
			}
			amount := parallax.HazeAmount(haze, t)
			img := l.Img
			parallax.ApplyHaze(img, hazeRGB, amount)
			ml := parallax.Layer{
				Index:        i,
				File:         fmt.Sprintf("layer-%d.png", i),
				Near:         parallax.Round6(l.Band.Near),
				Far:          parallax.Round6(l.Band.Far),
				MeanDepth:    parallax.Round6(l.MeanDepth),
				ScrollFactor: parallax.Round6(parallax.ScrollFactor(planeDepth, l.MeanDepth)),
				Haze:         parallax.Round6(amount),
				Objects:      l.Objects,
			}
			if overlapPx > 0 {
				if img, err = parallax.CrossfadeWrap(img, overlapPx); err != nil {
					return err
				}
				seam := parallax.Round6(parallax.SeamError(img))
				ml.SeamError = &seam
			}
			ml.Coverage = parallax.Round6(parallax.Coverage(img))
			if err := mediaexr.WritePNG(filepath.Join(out, ml.File), img); err != nil {
				return err
			}
			doc.Files = append(doc.Files, filepath.Join(out, ml.File))
			finals[i] = img
			factors[i] = ml.ScrollFactor
			manifest.Layers = append(manifest.Layers, ml)
		}
		doc.Diagnostics = append(doc.Diagnostics, parallaxLayerDiags(input, manifest)...)

		if previewSteps > 0 {
			strip, err := parallax.Preview(finals, factors, overlapPx > 0, parallax.PreviewOptions{
				Steps:      previewSteps,
				Travel:     sz.W,
				Background: color.RGBA{hazeRGB.R, hazeRGB.G, hazeRGB.B, 255},
				Marker:     color.RGBA{220, 40, 40, 255},
				Gap:        2,
			})
			if err != nil {
				return err
			}
			manifest.Preview = "preview.png"
			if err := mediaexr.WritePNG(filepath.Join(out, manifest.Preview), strip); err != nil {
				return err
			}
		}
		manifest.Godot, manifest.Unity, manifest.Unreal, manifest.NSGo = "parallax.tscn", "parallax-unity.json", "parallax-unreal.md", parallax.NSGoSceneFile
		unity, err := parallax.Unity(manifest, ppu)
		if err != nil {
			return err
		}
		nsgoScene, nsgoAtlases, err := parallax.NSGo(manifest)
		if err != nil {
			return err
		}
		mj, err := manifest.JSON()
		if err != nil {
			return err
		}
		for _, f := range []struct {
			name string
			data []byte
		}{
			{manifest.Godot, parallax.GodotScene(manifest, resPath)},
			{manifest.Unity, unity},
			{"KilnParallax.cs", []byte(parallax.UnityScript)},
			{manifest.Unreal, parallax.UnrealNotes(manifest)},
			{manifest.NSGo, nsgoScene},
			{"parallax.json", mj},
		} {
			p := filepath.Join(out, f.name)
			if err := mediaexr.WriteFile(p, f.data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
		}
		for _, f := range nsgoAtlases {
			p := filepath.Join(out, f.Name)
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
		}
		if manifest.Preview != "" {
			doc.Files = append(doc.Files, filepath.Join(out, manifest.Preview))
		}
		doc.Manifest = filepath.Join(out, "parallax.json")
		doc.Layers = manifest.Layers
		doc.MS = time.Since(t0).Milliseconds()
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%d parallax layers %dx%d -> %s\n", len(manifest.Layers), sz.W, sz.H, out)
			for _, l := range manifest.Layers {
				fmt.Fprintf(a.Stdout, "  %s  depth %.3g-%.3g  mean %.3g  scroll %.4g  haze %.2f  coverage %.1f%%\n",
					l.File, l.Near, l.Far, l.MeanDepth, l.ScrollFactor, l.Haze, l.Coverage*100)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// parallaxLayerDiags warns of layers of m that show nothing, and of a layer that scrolls faster than a nearer one, which happens when an object drawn whole reaches out of its band.
func parallaxLayerDiags(input string, m parallax.Manifest) []diag.Diagnostic {
	fix := "use fewer -layers, or put the band edges between the objects with -bands"
	if m.Split == clicore.ParallaxSplitObject {
		fix = "use -split depth, which cuts geometry at the band edges, or " + strings.TrimPrefix(fix, "use ")
	}
	warn := func(code, msg string) diag.Diagnostic {
		return diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageRender, File: input, Message: msg, Fix: fix}
	}
	var ds []diag.Diagnostic
	var empty []string
	nearer := -1
	for i, l := range m.Layers {
		if l.Coverage == 0 {
			empty = append(empty, l.File)
			continue
		}
		if nearer >= 0 && l.ScrollFactor > m.Layers[nearer].ScrollFactor {
			ds = append(ds, warn(diag.CodeParallaxLayerFaster, fmt.Sprintf("%s scrolls at %.4g, faster than the nearer %s at %.4g: an object in its band reaches nearer than the band", l.File, l.ScrollFactor, m.Layers[nearer].File, m.Layers[nearer].ScrollFactor)))
		}
		nearer = i
	}
	if len(empty) > 0 {
		ds = append(ds, warn(diag.CodeParallaxLayerEmpty, fmt.Sprintf("%d of %d layers show nothing: %s", len(empty), len(m.Layers), strings.Join(empty, ", "))))
	}
	return ds
}
