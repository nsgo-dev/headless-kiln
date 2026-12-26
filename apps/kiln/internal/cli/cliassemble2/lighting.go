package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// lightingCommand builds a calibrated Blender-style studio light rig for a 3D asset or injects one into an existing scene YAML.
var LightingCommand = &Command{
	Name:    "lighting",
	Args:    "[model" + clicore.ModelArgExts + " | scene.yaml]",
	Summary: "Build a calibrated studio light rig and exposure report for a GLB asset or scene YAML",
	Define:  defineLighting,
}

func defineLighting(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		style      = scenelighting.LightingStyleThreePoint
		keyKelvin  = scenelighting.DefaultKeyKelvin
		fillKelvin = scenelighting.DefaultFillKelvin
		rimKelvin  = scenelighting.DefaultRimKelvin
		contrast   = 0.0
		azimuth    = 0.0
		elevation  = 0.0
		intensity  = 1.0
		out        string
		list       bool
		asJSON     bool
	)
	styleNames := strings.Join(scenelighting.LightingRigStyleNames(), ", ")
	fs.StringVar(&style, "style", scenelighting.LightingStyleThreePoint, "studio light-rig `style`: "+styleNames)
	fs.Float64Var(&keyKelvin, "key-kelvin", scenelighting.DefaultKeyKelvin, "key light color temperature in `Kelvin` (1000-40000)")
	fs.Float64Var(&fillKelvin, "fill-kelvin", scenelighting.DefaultFillKelvin, "fill light color temperature in `Kelvin` (1000-40000)")
	fs.Float64Var(&rimKelvin, "rim-kelvin", scenelighting.DefaultRimKelvin, "rim light color temperature in `Kelvin` (1000-40000)")
	fs.Float64Var(&contrast, "contrast", 0, "key:fill contrast `ratio` (e.g. 2.0, 4.0, 8.0; 0 uses the style default)")
	fs.Float64Var(&azimuth, "azimuth", 0, "rotate the entire light rig around the subject in `degrees`")
	fs.Float64Var(&elevation, "elevation", 0, "offset light elevation angles in `degrees`")
	fs.Float64Var(&intensity, "intensity", 1.0, "overall rig intensity `multiplier` (>= 0)")
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <dir>/<stem>-<style>.scene.yaml for assets, out/<stem>-<style>.scene.yaml for scenes; '-' writes YAML to stdout; may be the input scene, which is then rewritten)")
	fs.BoolVar(&list, "list", false, "list available studio light-rig styles and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			if len(args) > 0 {
				return clicore.Usagef("lighting -list takes no positional arguments, got %d", len(args))
			}
			styles := scenelighting.LightingRigStyles()
			doc := clicore.LightingListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lighting"},
				Styles:     styles,
			}
			if !asJSON {
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				for _, s := range styles {
					fmt.Fprintf(tw, "%s\t%s\n", s.Name, s.Summary)
				}
				_ = tw.Flush()
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if len(args) != 1 {
			return clicore.Usagef("expected one model file or scene YAML path, got %d (or pass -list)", len(args))
		}

		resolvedStyle, err := scenelighting.LookupLightingRigStyle(style)
		if err != nil {
			return clicore.Usagef("-style: %v", err)
		}

		var keySet, fillSet, rimSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "key-kelvin":
				keySet = true
			case "fill-kelvin":
				fillSet = true
			case "rim-kelvin":
				rimSet = true
			}
		})

		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 {
			return clicore.Usagef("-intensity must be finite and >= 0, got %v", intensity)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
			return clicore.Usagef("-contrast must be finite and >= 0, got %v", contrast)
		}
		if math.IsNaN(azimuth) || math.IsInf(azimuth, 0) {
			return clicore.Usagef("-azimuth must be finite, got %v", azimuth)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) {
			return clicore.Usagef("-elevation must be finite, got %v", elevation)
		}
		for _, kv := range []struct {
			name string
			val  float64
		}{
			{"-key-kelvin", keyKelvin},
			{"-fill-kelvin", fillKelvin},
			{"-rim-kelvin", rimKelvin},
		} {
			if math.IsNaN(kv.val) || math.IsInf(kv.val, 0) || kv.val < scenelighting.MinKelvin || kv.val > scenelighting.MaxKelvin {
				return clicore.Usagef("%s must be between %.0f and %.0f K, got %v", kv.name, scenelighting.MinKelvin, scenelighting.MaxKelvin, kv.val)
			}
		}

		inPath := args[0]
		ext := strings.ToLower(filepath.Ext(inPath))
		isAsset := clicore.IsMeshModel(inPath)
		isScene := ext == ".yaml" || ext == ".yml"
		if !isAsset && !isScene {
			return clicore.Usagef("input %q must be a model file (.glb, .gltf, .obj, .stl, .fbx, .usda, .usdz, .dae, .3mf, .blend, .vox, .ply or .map) or a .scene.yaml file", inPath)
		}

		out = strings.TrimSpace(out)
		if out == "" {
			if isAsset {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				out = filepath.Join(filepath.Dir(inPath), stem+"-"+resolvedStyle.Name+".scene.yaml")
			} else {
				out = filepath.Join("out", clicore.MoodSceneStem(inPath)+"-"+resolvedStyle.Name+".scene.yaml")
			}
		}
		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}

		opts := scenelighting.LightingRigOptions{
			Style:        resolvedStyle.Name,
			Contrast:     contrast,
			AzimuthDeg:   azimuth,
			ElevationDeg: elevation,
			Intensity:    intensity,
		}
		if keySet {
			opts.KeyKelvin = keyKelvin
		}
		if fillSet {
			opts.FillKelvin = fillKelvin
		}
		if rimSet {
			opts.RimKelvin = rimKelvin
		}

		var (
			doc       *sceneformat.SceneDoc
			report    scenelighting.LightingRigReport
			ds        []diag.Diagnostic
			inputKind string
			model     *climesh.SceneModel
		)

		if isAsset {
			inputKind = "asset"
			var err error
			if model, err = climesh.OpenSceneModel(inPath, out); err != nil {
				return err
			}
			doc, report, ds, err = scenelighting.BuildLookdevStage(model.FS, model.Name, model.Ref, opts)
			if err != nil {
				return err
			}
		} else {
			inputKind = "scene"
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath})
			if err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			report, err = scenelighting.ApplyLightingRig(doc, opts)
			if err != nil {
				return err
			}
		}

		encoded, err := sceneformat.Encode(doc)
		if err != nil {
			return fmt.Errorf("encode scene: %w", err)
		}

		if out == "-" {
			_, err := a.Stdout.Write(encoded)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		var converted string
		if model != nil {
			if err := model.WriteConverted(); err != nil {
				return err
			}
			converted = model.Converted
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}

		res := clicore.LightingApplyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lighting", Diagnostics: ds},
			Input:      inPath,
			InputKind:  inputKind,
			Output:     out,
			Converted:  converted,
			Report:     report,
		}
		if !asJSON && converted != "" {
			fmt.Fprintln(a.Stdout, converted)
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, contrast=%.2g:1, ev100=%.2f, exposure=%.2g, lights=%d)\n",
				out, report.Style, report.ContrastRatio, report.RecommendedEV100, report.ExposureMultiplier, len(report.Lights))
		}
		return a.Finish(asJSON, &res, &res.JSONResult)
	}
}
