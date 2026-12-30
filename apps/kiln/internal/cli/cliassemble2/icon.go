package cliassemble2

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// iconCommand bakes crisp, tightly-framed 2D RPG/inventory item icons from 3D models or a directory of .glb files.
var IconCommand = &Command{
	Name:    "icon",
	Args:    "<model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | dir> | -catalog <items.yaml> | -achievement <manifest>",
	Summary: "Bake tightly-framed 2D RPG/inventory item icons with optional outline, drop shadow and rarity frames, one per item of an NSGo Game inventory catalog, or a game's achievement and trophy icons",
	Define:  defineIcon,
}

func defineIcon(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		outDir          string
		iconSize        int
		yaw             float64
		pitch           float64
		roll            float64
		pad             float64
		trim            bool
		outline         int
		outlineColorStr string
		dropShadow      bool
		rarityStr       string
		studioPreset    string
		studioRotate    float64
		fov             float64
		ss              int
		msaa            int
		device          string
		target          string
		isolateStr      string
		hideStr         string
		assetRoot       string
		vars            clicore.ModelVars
		jsonOut         bool
		ach             achievementFlags
		cat             catalogFlags
	)

	fs.StringVar(&out, "o", "", "output icon PNG `file` for single-file mode (default out/<name>-icon.png)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for batch mode (or single-file mode without -o)")
	fs.IntVar(&iconSize, "size", clicore.IconDefaultSize, fmt.Sprintf("square icon width and height in `pixels` (%d-%d)", clicore.IconMinSize, clicore.IconMaxSize))
	fs.Float64Var(&yaw, "yaw", 35, "camera azimuth angle in `degrees` around world Y")
	fs.Float64Var(&pitch, "pitch", 20, "camera elevation angle in `degrees` (-89 to 89)")
	fs.Float64Var(&roll, "roll", 0, "camera roll angle in `degrees` around the view axis (e.g. 35 for diagonal weapons)")
	fs.Float64Var(&pad, "pad", 0.12, "fractional margin on each side of the framed item (0 to 0.45)")
	fs.BoolVar(&trim, "trim", true, "auto-crop empty alpha margin and scale/center the item inside (1 - 2*pad) of the canvas")
	fs.IntVar(&outline, "outline", 0, fmt.Sprintf("silhouette ink outline thickness in `pixels` (0-%d, 0 disables)", clicore.IconMaxOutline))
	fs.StringVar(&outlineColorStr, "outline-color", "#000000", "hex `#rrggbb` silhouette outline colour")
	fs.BoolVar(&dropShadow, "drop-shadow", false, "add a soft offset drop shadow behind the item")
	fs.StringVar(&rarityStr, "rarity", mediatexdelight.IconRarityNone, "optional RPG rarity backdrop and rounded border `tier`: none, common, uncommon, rare, epic or legendary")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetProduct, "studio lighting `preset`: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.Float64Var(&fov, "fov", 35, "vertical field of view in `degrees` (10-90)")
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
	defineAchievementFlags(fs, &ach)
	defineCatalogFlags(fs, &cat)

	return func(args []string) error {
		if cat.catalog != "" {
			if ach.manifest != "" {
				return clicore.Usagef("-catalog and -achievement are mutually exclusive")
			}
			if len(args) != 0 {
				return clicore.Usagef("icon -catalog reads its models from -models and -model-map and takes no argument, got %d", len(args))
			}
			if out != "" {
				return clicore.Usagef("-o cannot be used with -catalog; use -out-dir")
			}
		} else if err := cat.checkUnused(fs); err != nil {
			return err
		}
		if ach.manifest != "" {
			if len(args) != 0 {
				return clicore.Usagef("icon -achievement reads its models from the manifest and takes no argument, got %d", len(args))
			}
			var conflict error
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "o":
					conflict = clicore.Usagef("-o cannot be used with -achievement; use -out-dir")
				case "size":
					conflict = clicore.Usagef("-size cannot be used with -achievement; use -sizes")
				}
			})
			if conflict != nil {
				return conflict
			}
		} else if err := ach.checkUnused(fs); err != nil {
			return err
		}
		if ach.manifest == "" && cat.catalog == "" && len(args) != 1 {
			return clicore.Usagef("icon takes one model/scene file or a directory of .glb files, got %d arguments", len(args))
		}
		if iconSize < clicore.IconMinSize || iconSize > clicore.IconMaxSize {
			return clicore.Usagef("-size must be between %d and %d, got %d", clicore.IconMinSize, clicore.IconMaxSize, iconSize)
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if iconSize*ss > clicore.MaxEdge {
			return clicore.Usagef("-size %d with -ss %d renders at %dx%d, larger than %dx%d", iconSize, ss, iconSize*ss, iconSize*ss, clicore.MaxEdge, clicore.MaxEdge)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return clicore.Usagef("-yaw must be finite, got %v", yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < -89 || pitch > 89 {
			return clicore.Usagef("-pitch must be between -89 and 89, got %v", pitch)
		}
		if math.IsNaN(roll) || math.IsInf(roll, 0) {
			return clicore.Usagef("-roll must be finite, got %v", roll)
		}
		if math.IsNaN(pad) || math.IsInf(pad, 0) || pad < 0 || pad > 0.45 {
			return clicore.Usagef("-pad must be between 0 and 0.45, got %v", pad)
		}
		if math.IsNaN(fov) || math.IsInf(fov, 0) || fov < 10 || fov > 90 {
			return clicore.Usagef("-fov must be between 10 and 90, got %v", fov)
		}
		if outline < 0 || outline > clicore.IconMaxOutline {
			return clicore.Usagef("-outline must be between 0 and %d, got %d", clicore.IconMaxOutline, outline)
		}
		outlineCol, err := climesh.ParseNamedHexColor("-outline-color", outlineColorStr)
		if err != nil {
			return err
		}
		rarity, err := mediatexdelight.ParseIconRarity(rarityStr)
		if err != nil {
			return clicore.Usagef("-rarity %v", err)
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

		if ach.manifest != "" {
			return a.runAchievements(ach, achievementRender{
				assetRoot: assetRoot, ss: ss, msaa: msaa, device: parsedDevice, vars: vars, json: jsonOut,
				target: target, isoIDs: isoIDs, hideIDs: hideIDs, preset: preset, studioRotate: studioRotate,
				yaw: yaw, pitch: pitch, roll: roll, fov: fov,
				icon:   mediatexdelight.IconOptions{Trim: trim, Pad: pad, Outline: outline, OutlineColor: outlineCol, DropShadow: dropShadow},
				rarity: rarity, outDir: outDir,
			})
		}

		c := &clicore.Common{
			AssetRoot: assetRoot,
			Size:      clicore.Size{W: iconSize, H: iconSize},
			Ss:        ss,
			Msaa:      msaa,
			Fxaa:      "auto",
			FxaaMode:  rendercore.FXAAAuto,
			Device:    parsedDevice,
			Json:      jsonOut,
			Renders:   true,
			Vars:      vars,
		}
		iconOpts := mediatexdelight.IconOptions{
			Size:         iconSize,
			Trim:         trim,
			Pad:          pad,
			Outline:      outline,
			OutlineColor: outlineCol,
			DropShadow:   dropShadow,
			Rarity:       rarity,
		}

		if cat.catalog != "" {
			return a.runCatalog(cat, outDir, c, iconSize, rarity, func(src, dst string) (clicore.IconEntry, []diag.Diagnostic, error) {
				entry, ds, _, err := a.BakeOneIcon(src, dst, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts)
				return entry, ds, err
			})
		}

		inputPath := args[0]
		doc := clicore.IconResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "icon", Diagnostics: []diag.Diagnostic{}},
			Input:        inputPath,
			Size:         iconSize,
			Yaw:          yaw,
			Pitch:        pitch,
			Roll:         roll,
			Pad:          pad,
			Trim:         trim,
			Outline:      outline,
			DropShadow:   dropShadow,
			Rarity:       rarity,
			StudioPreset: preset,
			GOARCH:       runtime.GOARCH,
		}
		if outline > 0 {
			doc.OutlineColor = mediacore.HexColor(outlineCol)
		}

		info, statErr := os.Stat(inputPath)
		if statErr == nil && info.IsDir() {
			if out != "" {
				return clicore.Usagef("-o cannot be used with a directory input; use -out-dir")
			}
			entries, err := os.ReadDir(inputPath)
			if err != nil {
				return err
			}
			var glbFiles []string
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.EqualFold(filepath.Ext(e.Name()), ".glb") {
					glbFiles = append(glbFiles, e.Name())
				}
			}
			slices.Sort(glbFiles)
			if len(glbFiles) == 0 {
				return fmt.Errorf("no .glb files found in %s", inputPath)
			}
			if outDir == "" {
				outDir = filepath.Join("out", filepath.Base(filepath.Clean(inputPath))+"-icons")
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			doc.OutDir = outDir

			for _, name := range glbFiles {
				srcFile := filepath.Join(inputPath, name)
				stem := strings.TrimSuffix(name, filepath.Ext(name))
				dstFile := filepath.Join(outDir, stem+".png")
				entry, ds, _, err := a.BakeOneIcon(srcFile, dstFile, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts)
				if err != nil {
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if diag.HasErrors(ds) {
					diag.Sort(doc.Diagnostics)
					return a.Finish(jsonOut, &doc, &doc.JSONResult)
				}
				doc.Icons = append(doc.Icons, entry)
				if !jsonOut {
					fmt.Fprintln(a.Stdout, dstFile)
				}
			}
			diag.Sort(doc.Diagnostics)
			doc.Count = len(doc.Icons)
			if c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		// Single-file mode.
		if out != "" && outDir != "" {
			return clicore.Usagef("-o and -out-dir are mutually exclusive")
		}
		if err := clibakemaps.RequireModelVars(c.Vars, inputPath); err != nil {
			return err
		}
		if out == "" {
			if outDir != "" {
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return err
				}
				out = filepath.Join(outDir, clicore.SceneBase(inputPath)+".png")
			} else {
				out = filepath.Join("out", clicore.SceneBase(inputPath)+"-icon.png")
			}
		}

		entry, ds, cacheUse, err := a.BakeOneIcon(inputPath, out, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts)
		if err != nil {
			return err
		}
		doc.BuildCache = cacheUse
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		diag.Sort(doc.Diagnostics)
		if c.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		}
		if diag.HasErrors(doc.Diagnostics) {
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}
		doc.Output = entry.Output
		doc.FillRatio = entry.FillRatio
		doc.PixelHash = entry.PixelHash
		doc.Count = 1
		doc.Icons = []clicore.IconEntry{entry}
		if !jsonOut {
			fmt.Fprintln(a.Stdout, entry.Output)
		}
		return a.Finish(jsonOut, &doc, &doc.JSONResult)
	}
}

func (a *App) BakeOneIcon(
	srcPath, outPath string,
	c *clicore.Common,
	target string,
	isoIDs, hideIDs []string,
	preset string,
	studioRotate, yaw, pitch, roll, fov float64,
	iconOpts mediatexdelight.IconOptions,
) (clicore.IconEntry, []diag.Diagnostic, climesh.BuildCacheUse, error) {
	raw, ds, cacheUse, err := a.RenderIconSubject(srcPath, c, target, isoIDs, hideIDs, preset, studioRotate, yaw, pitch, roll, fov, iconOpts.Size)
	if err != nil || diag.HasErrors(ds) {
		return clicore.IconEntry{}, ds, cacheUse, err
	}

	composed, stats := mediatexdelight.ComposeIcon(raw, iconOpts)
	if err := climesh.WritePNGFile(outPath, composed); err != nil {
		return clicore.IconEntry{}, nil, cacheUse, err
	}

	return clicore.IconEntry{
		Input:     srcPath,
		Output:    outPath,
		Size:      iconOpts.Size,
		FillRatio: stats.FillRatio,
		PixelHash: renderanime.PixelHash(composed),
	}, ds, cacheUse, nil
}

// RenderIconSubject renders srcPath as kiln icon frames it, lit by the studio preset on a transparent size×size canvas, before any trimming, outline or shadow; an empty frame comes back as a transparent image. Load and framing problems return as error diagnostics with a nil image.
func (a *App) RenderIconSubject(
	srcPath string,
	c *clicore.Common,
	target string,
	isoIDs, hideIDs []string,
	preset string,
	studioRotate, yaw, pitch, roll, fov float64,
	size int,
) (*image.RGBA, []diag.Diagnostic, climesh.BuildCacheUse, error) {
	in, err := LoadRenderInputs(srcPath, c)
	if err != nil {
		return nil, nil, "", err
	}
	if diag.HasErrors(in.Ds) {
		return nil, in.Ds, in.BuildCache, nil
	}

	restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, isoIDs, hideIDs)
	if err != nil {
		return nil, nil, in.BuildCache, clicore.Usagef("%v", err)
	}
	defer restoreVis()

	defer scenecore7.ApplyStudioLightingWith(in.Sc.Built, scenecore3.StudioOptions{
		Preset:    preset,
		RotateDeg: studioRotate,
	})()

	bounds, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
	if err != nil {
		return nil, nil, in.BuildCache, clicore.Usagef("-target: %v", err)
	}
	if !ok {
		ds := append(in.Ds, climesh.EmptyRenderDiag(srcPath, nil, renderlookdev.Stats{}))
		return nil, ds, in.BuildCache, nil
	}

	cam := clicore.IconCamera(bounds, yaw, pitch, roll, fov)

	opts := c.RenderOptions()
	opts.W = size
	opts.H = size
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true

	sess, err := renderanime.NewSession(in.Sc.Built, opts)
	if err != nil {
		return nil, nil, in.BuildCache, err
	}
	wasUnpinned := c.Pinned == nil
	c.PinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.WarnDevice(*c.Pinned)
	}

	raw, _, ferr := sess.Frame(cam)
	if closeErr := sess.Close(); closeErr != nil && ferr == nil {
		ferr = closeErr
	}
	if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
		return nil, nil, in.BuildCache, fmt.Errorf("icon render %s: %w", srcPath, ferr)
	}
	if raw == nil {
		raw = image.NewRGBA(image.Rect(0, 0, size, size))
	}
	return raw, in.Ds, in.BuildCache, nil
}
