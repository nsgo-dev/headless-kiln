package cli

import (
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneinspect"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

// litShading reports whether shading reads the scene's lights: lit draws with them and clay keeps them under its grey material.
func litShading(shading string) bool {
	return shading == rendercore.ShadingLit || shading == rendercore.ShadingClay
}

// noLightsDiags is kiln check's no-lights warning for a render whose shading reads the scene's lights and that -studio does not light.
func noLightsDiags(sc *sceneclothedit1.Scene, shading string, studio bool) []diag.Diagnostic {
	if studio || !litShading(shading) {
		return nil
	}
	if d, ok := sceneinspect.NoLightsDiagnostic(sc); ok {
		return []diag.Diagnostic{d}
	}
	return nil
}

// Thresholds of a blank image, in 8-bit channel values: a dark pixel is at most blankDark in every channel, and a flat image keeps every pixel within blankFlat of the first in every channel.
const (
	blankDark      = 8
	blankDarkShare = 0.99
	blankFlat      = 2
)

// blankImage reports how a rendered image is blank: "nearly black" when at least 99% of its opaque pixels are dark, or "a single colour" when every opaque pixel is within blankFlat of the first. Transparent pixels are left out, so -transparent's background does not count, and an image with no opaque pixel is empty-render's to report.
func blankImage(img *image.RGBA) (string, bool) {
	if img == nil {
		return "", false
	}
	b := img.Bounds()
	var opaque, dark int
	var first [3]int
	flat := true
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		for i := 0; i+3 < len(row); i += 4 {
			if row[i+3] == 0 {
				continue
			}
			r, g, bl := int(row[i]), int(row[i+1]), int(row[i+2])
			if opaque == 0 {
				first = [3]int{r, g, bl}
			} else if flat && (absInt(r-first[0]) > blankFlat || absInt(g-first[1]) > blankFlat || absInt(bl-first[2]) > blankFlat) {
				flat = false
			}
			opaque++
			if r <= blankDark && g <= blankDark && bl <= blankDark {
				dark++
			}
		}
	}
	switch {
	case opaque == 0:
		return "", false
	case float64(dark) >= blankDarkShare*float64(opaque):
		return "nearly black", true
	case flat:
		return fmt.Sprintf("a single colour, #%02x%02x%02x", first[0], first[1], first[2]), true
	}
	return "", false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// blankRenders collects the frames or views of a lit render whose image is blank, for one blank-render warning.
type blankRenders struct {
	lit    bool
	frames []int
	views  []string
	why    string
	any    bool
}

// add checks one rendered image, the frame numbered frame (0 for a single image) or the view named view.
func (b *blankRenders) add(frame int, view string, img *image.RGBA) {
	if !b.lit {
		return
	}
	why, ok := blankImage(img)
	if !ok {
		return
	}
	if !b.any {
		b.why, b.any = why, true
	}
	if frame > 0 {
		b.frames = append(b.frames, frame)
	}
	if view != "" {
		b.views = append(b.views, view)
	}
}

// diags is the blank-render warning for file, or nil when every image showed something.
func (b *blankRenders) diags(file string) []diag.Diagnostic {
	if !b.any {
		return nil
	}
	subject := "the image is"
	switch {
	case len(b.views) > 0:
		subject = "the " + strings.Join(b.views, ", ") + " views are"
	case len(b.frames) > 0:
		subject = "the listed frames are"
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeBlankRender, Stage: diag.StageRender, File: file,
		Frames:  diag.Ranges(b.frames),
		Message: fmt.Sprintf("%s %s although something was drawn", subject, b.why),
		Fix:     "light the scene or raise its lights' intensity or exposure, and check the camera is not inside an object; kiln inspect lists the lights and what is in view",
	}}
}

// lightingCommand builds a calibrated Blender-style studio light rig for a 3D asset or injects one into an existing scene YAML.
var lightingCommand = &command{
	name:    "lighting",
	args:    "[asset.glb | scene.yaml]",
	summary: "Build a calibrated studio light rig and exposure report for a GLB asset or scene YAML",
	define:  defineLighting,
}

type lightingListResult struct {
	result
	Styles []scenelighting.LightingRigStyle `json:"styles"`
}

type lightingApplyResult struct {
	result
	Input     string                          `json:"input"`
	InputKind string                          `json:"inputKind"`
	Output    string                          `json:"output"`
	Report    scenelighting.LightingRigReport `json:"report"`
}

func defineLighting(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <dir>/<stem>-<style>.scene.yaml for assets, out/<stem>-<style>.scene.yaml for scenes; '-' writes YAML to stdout)")
	fs.BoolVar(&list, "list", false, "list available studio light-rig styles and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			if len(args) > 0 {
				return usagef("lighting -list takes no positional arguments, got %d", len(args))
			}
			styles := scenelighting.LightingRigStyles()
			doc := lightingListResult{
				result: result{Version: jsonVersion, Command: "lighting"},
				Styles: styles,
			}
			if !asJSON {
				tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
				for _, s := range styles {
					fmt.Fprintf(tw, "%s\t%s\n", s.Name, s.Summary)
				}
				_ = tw.Flush()
			}
			return a.finish(asJSON, &doc, &doc.result)
		}

		if len(args) != 1 {
			return usagef("expected one .glb asset or scene YAML path, got %d (or pass -list)", len(args))
		}

		resolvedStyle, err := scenelighting.LookupLightingRigStyle(style)
		if err != nil {
			return usagef("-%v", err)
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
			return usagef("-intensity must be finite and >= 0, got %v", intensity)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
			return usagef("-contrast must be finite and >= 0, got %v", contrast)
		}
		if math.IsNaN(azimuth) || math.IsInf(azimuth, 0) {
			return usagef("-azimuth must be finite, got %v", azimuth)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) {
			return usagef("-elevation must be finite, got %v", elevation)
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
				return usagef("%s must be between %.0f and %.0f K, got %v", kv.name, scenelighting.MinKelvin, scenelighting.MaxKelvin, kv.val)
			}
		}

		inPath := args[0]
		ext := strings.ToLower(filepath.Ext(inPath))
		isAsset := ext == ".glb" || ext == ".gltf" || ext == ".obj" || ext == ".stl"
		isScene := ext == ".yaml" || ext == ".yml"
		if !isAsset && !isScene {
			return usagef("input %q must be a .glb/.gltf/.obj/.stl asset or .scene.yaml file", inPath)
		}

		out = strings.TrimSpace(out)
		if out == "" {
			if isAsset {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				out = filepath.Join(filepath.Dir(inPath), stem+"-"+resolvedStyle.Name+".scene.yaml")
			} else {
				out = filepath.Join("out", moodSceneStem(inPath)+"-"+resolvedStyle.Name+".scene.yaml")
			}
		}
		if out == "-" && asJSON {
			return usagef("-o - cannot be combined with -json")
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
		)

		if isAsset {
			inputKind = "asset"
			absModel, err := filepath.Abs(inPath)
			if err != nil {
				return err
			}
			if _, err := os.Stat(absModel); err != nil {
				return err
			}
			modelDir := filepath.Dir(absModel)
			modelBase := filepath.Base(absModel)
			modelRef := modelBase
			if out != "-" {
				if absOut, err := filepath.Abs(out); err == nil {
					if rel, err := filepath.Rel(filepath.Dir(absOut), absModel); err == nil && !strings.HasPrefix(rel, "..") {
						modelRef = filepath.ToSlash(rel)
					}
				}
			}
			doc, report, ds, err = scenelighting.BuildLookdevStage(os.DirFS(modelDir), modelBase, modelRef, opts)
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
			_, err := a.stdout.Write(encoded)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}

		res := lightingApplyResult{
			result:    result{Version: jsonVersion, Command: "lighting", Diagnostics: ds},
			Input:     inPath,
			InputKind: inputKind,
			Output:    out,
			Report:    report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, contrast=%.2g:1, ev100=%.2f, exposure=%.2g, lights=%d)\n",
				out, report.Style, report.ContrastRatio, report.RecommendedEV100, report.ExposureMultiplier, len(report.Lights))
		}
		return a.finish(asJSON, &res, &res.result)
	}
}
