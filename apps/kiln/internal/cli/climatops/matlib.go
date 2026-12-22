package climatops

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MatlibCommand = &cliassemble2.Command{
	Name:    "matlib",
	Summary: "List physically calibrated game PBR material presets or build a lookdev swatch of one; kiln matswap -library applies one to a model",
	Define:  defineMatLib,
}

type MatlibListResult struct {
	clicore.JSONResult
	Operation string                        `json:"operation"`
	Category  string                        `json:"category,omitempty"`
	Count     int                           `json:"count"`
	Presets   []authornormal.MaterialPreset `json:"presets"`
}

type MatlibSwatchResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	authornormal.SwatchReport
}

func defineMatLib(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		list           bool
		categoryRaw    string
		swatchPreset   string
		tint           string
		roughnessDelta float64
		emissiveScale  float64
		out            string
		asJSON         bool
	)

	fs.BoolVar(&list, "list", false, "list physically calibrated PBR material presets and exit")
	fs.StringVar(&categoryRaw, "category", "", "list: filter presets by `category`: metals, natural, scifi or character")
	fs.StringVar(&swatchPreset, "swatch", "", "generate a lookdev shader-ball swatch GLB for `preset` ("+strings.Join(authornormal.MaterialPresetNames(), ", ")+"); kiln matswap -library <preset> applies one to a model")
	fs.StringVar(&tint, "tint", "", "swatch: sRGB hex base color multiplier `#RRGGBB` or #RRGGBBAA")
	fs.Float64Var(&roughnessDelta, "roughness-delta", 0, "swatch: additive roughness offset `delta` clamped to [0, 1]")
	fs.Float64Var(&emissiveScale, "emissive-scale", 1, "swatch: emissive intensity `multiplier` (>= 0)")
	fs.StringVar(&out, "o", "", "output GLB `file` for -swatch")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		modes := 0
		if list {
			modes++
		}
		if strings.TrimSpace(swatchPreset) != "" {
			modes++
		}
		if modes == 0 {
			return clicore.Usagef("matlib requires -list or -swatch <preset>; kiln matswap -library <preset> -o <out.glb> <input.glb> applies a preset to a model")
		}
		if modes > 1 {
			return clicore.Usagef("-list and -swatch are mutually exclusive")
		}

		if list {
			if len(args) != 0 {
				return clicore.Usagef("matlib -list takes no positional arguments, got %d", len(args))
			}
			for _, f := range []string{"tint", "roughness-delta", "emissive-scale", "o"} {
				if set[f] {
					return clicore.Usagef("-%s is not used with -list", f)
				}
			}
			cat, err := authornormal.ParseMaterialCategory(categoryRaw)
			if err != nil {
				return clicore.Usagef("-category: %v", err)
			}
			presets := authornormal.MaterialPresets(cat)
			doc := MatlibListResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
					Command:     "matlib",
					Diagnostics: []diag.Diagnostic{},
				},
				Operation: "list",
				Category:  string(cat),
				Count:     len(presets),
				Presets:   presets,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				printMatLibList(w, presets)
			})
		}

		if set["category"] {
			return clicore.Usagef("-category is only used with -list")
		}
		if math.IsNaN(roughnessDelta) || math.IsInf(roughnessDelta, 0) {
			return clicore.Usagef("-roughness-delta must be finite, got %v", roughnessDelta)
		}
		if set["emissive-scale"] && (math.IsNaN(emissiveScale) || math.IsInf(emissiveScale, 0) || emissiveScale < 0) {
			return clicore.Usagef("-emissive-scale must be finite and >= 0, got %v", emissiveScale)
		}
		if out != "" && strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		adj := authornormal.MaterialAdjustOptions{
			Tint:             tint,
			RoughnessDelta:   roughnessDelta,
			EmissiveScale:    emissiveScale,
			HasEmissiveScale: set["emissive-scale"],
		}

		if len(args) != 0 {
			return clicore.Usagef("matlib -swatch takes no positional arguments, got %d; kiln matswap -library <preset> applies a preset to a model", len(args))
		}
		preset, ok := authornormal.LookupMaterialPreset(swatchPreset)
		if !ok {
			return clicore.Usagef("-swatch: unknown material preset %q", swatchPreset)
		}
		built, rep, err := authornormal.BuildMaterialSwatch(preset.Name, adj)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", preset.Name+"-swatch.glb")
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return fmt.Errorf("matlib swatch export: %w", err)
		}
		if preset.Shading != nil {
			if glbBytes, err = authornormal.TagShadingGLB(glbBytes, []string{preset.Name}, preset.Shading.Role); err != nil {
				return fmt.Errorf("matlib swatch export: %w", err)
			}
		}
		if err := cliuv.WriteBytesAtomic(out, glbBytes); err != nil {
			return err
		}
		doc := MatlibSwatchResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "matlib",
				Diagnostics: []diag.Diagnostic{},
			},
			Operation:    "swatch",
			File:         out,
			Bytes:        len(glbBytes),
			SwatchReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (preset=%s, verts=%d, tris=%d, %d bytes)\n",
				out, rep.Preset, rep.Vertices, rep.Triangles, doc.Bytes)
		})

	}
}

func printMatLibList(w io.Writer, presets []authornormal.MaterialPreset) {
	byCat := map[authornormal.MaterialCategory][]authornormal.MaterialPreset{}
	for _, p := range presets {
		byCat[p.Category] = append(byCat[p.Category], p)
	}
	first := true
	for _, cat := range authornormal.MaterialCategories() {
		group := byCat[cat]
		if len(group) == 0 {
			continue
		}
		if !first {
			fmt.Fprintln(w)
		}
		first = false
		fmt.Fprintf(w, "[%s]\n", cat)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tLINEAR RGB\tALPHA\tMETAL\tROUGH\tIOR\tALPHA_MODE\tEMISSIVE")
		for _, p := range group {
			em := "-"
			if p.Emissive[0] > 0 || p.Emissive[1] > 0 || p.Emissive[2] > 0 {
				if p.EmissiveStrength > 0 && p.EmissiveStrength != 1 {
					em = fmt.Sprintf("(%.2f,%.2f,%.2f)*%.2g", p.Emissive[0], p.Emissive[1], p.Emissive[2], p.EmissiveStrength)
				} else {
					em = fmt.Sprintf("(%.2f,%.2f,%.2f)", p.Emissive[0], p.Emissive[1], p.Emissive[2])
				}
			}
			fmt.Fprintf(tw, "%s\t(%.3f,%.3f,%.3f)\t%.2f\t%.2f\t%.2f\t%.2f\t%s\t%s\n",
				p.Name, p.BaseColor[0], p.BaseColor[1], p.BaseColor[2], p.BaseColor[3],
				p.Metallic, p.Roughness, p.IOR, p.AlphaMode, em)
		}
		_ = tw.Flush()
	}
}
