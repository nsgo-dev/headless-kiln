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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var MatlibCommand = &cliassemble2.Command{
	Name:    "matlib",
	Args:    "[input.glb]",
	Summary: "Inspect, apply or swatch physically calibrated game PBR material presets on GLB assets",
	Define:  defineMatLib,
}

type MatlibListResult struct {
	clicore.JSONResult
	Operation string                        `json:"operation"`
	Category  string                        `json:"category,omitempty"`
	Count     int                           `json:"count"`
	Presets   []authornormal.MaterialPreset `json:"presets"`
}

type MatlibApplyResult struct {
	clicore.JSONResult
	Operation string `json:"operation"`
	Model     string `json:"model"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	authornormal.MaterialApplyReport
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
		applyPreset    string
		swatchPreset   string
		slot           string
		tint           string
		roughnessDelta float64
		emissiveScale  float64
		out            string
		asJSON         bool
	)

	fs.BoolVar(&list, "list", false, "list physically calibrated PBR material presets and exit")
	fs.StringVar(&categoryRaw, "category", "", "list: filter presets by `category`: metals, natural, scifi or character")
	fs.StringVar(&applyPreset, "apply", "", "apply calibrated PBR `preset` to <input.glb> ("+strings.Join(authornormal.MaterialPresetNames(), ", ")+")")
	fs.StringVar(&swatchPreset, "swatch", "", "generate a lookdev shader-ball swatch GLB for `preset`")
	fs.StringVar(&slot, "slot", "", "apply: target material slot `name-or-index` (default updates all slots)")
	fs.StringVar(&tint, "tint", "", "apply/swatch: sRGB hex base color multiplier `#RRGGBB` or `#RRGGBBAA`")
	fs.Float64Var(&roughnessDelta, "roughness-delta", 0, "apply/swatch: additive roughness offset `delta` clamped to [0, 1]")
	fs.Float64Var(&emissiveScale, "emissive-scale", 1, "apply/swatch: emissive intensity `multiplier` (>= 0)")
	fs.StringVar(&out, "o", "", "output GLB `file` for -apply or -swatch")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		modes := 0
		if list {
			modes++
		}
		if strings.TrimSpace(applyPreset) != "" {
			modes++
		}
		if strings.TrimSpace(swatchPreset) != "" {
			modes++
		}
		if modes == 0 {
			return clicore.Usagef("matlib requires one of -list, -apply <preset> or -swatch <preset>")
		}
		if modes > 1 {
			return clicore.Usagef("-list, -apply and -swatch are mutually exclusive")
		}

		if list {
			if len(args) != 0 {
				return clicore.Usagef("matlib -list takes no positional arguments, got %d", len(args))
			}
			for _, f := range []string{"slot", "tint", "roughness-delta", "emissive-scale", "o"} {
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

		if strings.TrimSpace(swatchPreset) != "" {
			if len(args) != 0 {
				return clicore.Usagef("matlib -swatch takes no positional arguments, got %d", len(args))
			}
			if set["slot"] {
				return clicore.Usagef("-slot is only used with -apply")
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

		// -apply mode
		if len(args) != 1 {
			return clicore.Usagef("matlib -apply takes one input model file, got %d arguments", len(args))
		}
		preset, ok := authornormal.LookupMaterialPreset(applyPreset)
		if !ok {
			return clicore.Usagef("-apply: unknown material preset %q", applyPreset)
		}
		if _, err := authornormal.ResolveMaterialPreset(preset, adj); err != nil {
			return clicore.Usagef("%v", err)
		}

		modelPath := args[0]
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(modelPath)+"-"+preset.Name+".glb")
		}

		sc, ds, err := climesh.LoadMeshInput(modelPath)
		if err != nil && sc == nil {
			return err
		}
		doc := MatlibApplyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "matlib", Diagnostics: ds},
			Operation:  "apply",
			Model:      modelPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authornormal.ApplyMaterialPreset(sc.Built, authornormal.MaterialApplyOptions{
			Preset:                preset.Name,
			Slot:                  slot,
			MaterialAdjustOptions: adj,
		})
		if err != nil {
			return err
		}
		glbBytes, err := matOpsGLB(sc.Built)
		if err != nil {
			return err
		}
		if preset.Shading != nil {
			if glbBytes, err = authornormal.TagShadingGLB(glbBytes, rep.MatchedSlots, preset.Shading.Role); err != nil {
				return fmt.Errorf("matlib apply: %w", err)
			}
		}
		if err := cliuv.WriteBytesAtomic(out, glbBytes); err != nil {
			return err
		}
		doc.MaterialApplyReport = rep
		doc.File = out
		doc.Bytes = len(glbBytes)
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s (preset=%s, slots=%d/%d, parts=%d, %d bytes)\n",
				out, rep.Preset, len(rep.MatchedSlots), rep.TotalSlots, rep.ModifiedParts, doc.Bytes)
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
