package climatops

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var KitbashCommand = &cliassemble2.Command{
	Name:    "kitbash",
	Args:    "<spec.kitbash.yaml>",
	Summary: "Combine modular 3D parts from a *.kitbash.yaml spec into single or batch variants, dropping skins and clips; to put a weapon or gear on a rigged, animated character use kiln socket -attach",
	Define:  defineKitbash,
}

type kitbashVariantOutput struct {
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	scenevertex.KitbashVariantReport
}

type KitbashResult struct {
	clicore.JSONResult
	Spec               string                 `json:"spec"`
	Seed               int64                  `json:"seed"`
	Count              int                    `json:"count"`
	UniqueCombinations int                    `json:"uniqueCombinations"`
	MergeMaterials     bool                   `json:"mergeMaterials,omitempty"`
	OutDir             string                 `json:"outDir,omitempty"`
	File               string                 `json:"file,omitempty"`
	Bytes              int                    `json:"bytes,omitempty"`
	Variants           []kitbashVariantOutput `json:"variants"`
}

func kitbashStem(specPath string) string {
	base := filepath.Base(specPath)
	for _, suf := range []string{".kitbash.yaml", ".kitbash.yml", ".yaml", ".yml"} {
		if strings.HasSuffix(strings.ToLower(base), suf) {
			stem := base[:len(base)-len(suf)]
			if stem != "" {
				return stem
			}
		}
	}
	return "kitbash"
}

func defineKitbash(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out            string
		outDir         string
		count          int
		seed           int64
		palette        string
		mergeMaterials bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output `.glb` file for single-variant export (default out/<name>.glb when -count is 1)")
	fs.IntVar(&count, "count", 1, "number `N` of modular variants to generate (>= 1)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for batch variants (variant_000.glb, variant_001.glb, ...)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed`")
	fs.StringVar(&palette, "palette", "", "force a named `palette` from the spec instead of weighted random selection")
	fs.BoolVar(&mergeMaterials, "merge-materials", false, "deduplicate matching materials and join compatible static rigid parts to reduce draw calls")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("kitbash takes one *.kitbash.yaml spec file, got %d arguments", len(args))
		}
		if count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}
		if out != "" && outDir != "" {
			return clicore.Usagef("-o and -out-dir are mutually exclusive")
		}
		if out != "" && count > 1 {
			return clicore.Usagef("-o cannot be used with -count %d; use -out-dir <dir> for batch export", count)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		specPath := args[0]
		raw, err := os.ReadFile(specPath)
		if err != nil {
			return err
		}
		spec, err := scenevertex.ParseKitbashSpec(raw)
		if err != nil {
			return err
		}

		stem := kitbashStem(specPath)
		batchMode := count > 1 || outDir != ""
		if batchMode {
			if outDir == "" {
				outDir = filepath.Join("out", stem+"-variants")
			}
		} else if out == "" {
			out = filepath.Join("out", stem+".glb")
		}

		plans, err := scenevertex.PlanKitbashVariants(spec, scenevertex.KitbashPlanOptions{
			Count:   count,
			Seed:    seed,
			Palette: palette,
		})
		if err != nil {
			return err
		}

		doc := KitbashResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "kitbash",
				Diagnostics: []diag.Diagnostic{},
			},
			Spec:           specPath,
			Seed:           seed,
			Count:          len(plans),
			MergeMaterials: mergeMaterials,
			OutDir:         outDir,
			Variants:       make([]kitbashVariantOutput, 0, len(plans)),
		}

		// Preload each unique asset referenced by the chosen plans once.
		specDir := filepath.Dir(specPath)
		assets := make(map[string]*sceneclothedit1.Scene)
		for _, plan := range plans {
			for _, ch := range plan.Choices {
				if ch.Skipped || ch.File == "" {
					continue
				}
				if _, ok := assets[ch.File]; ok {
					continue
				}
				resolved := ch.File
				if !filepath.IsAbs(resolved) {
					resolved = filepath.Join(specDir, resolved)
				}
				sc, ds, _, loadErr := clibakemaps.LoadBakeInput(resolved)
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if loadErr != nil {
					return fmt.Errorf("load asset %q: %w", ch.File, loadErr)
				}
				if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
					return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
				}
				doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(ch.File, "kitbash", "rig and animate the assembled model, or add parts to an animated one with kiln socket -attach, which keeps its skin and clips")...)
				doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, ch.File, "kitbash")...)
				assets[ch.File] = sc
			}
		}

		uniqueSigs := make(map[string]bool, len(plans))
		buildOpts := scenevertex.KitbashBuildOptions{
			MergeMaterials: mergeMaterials,
			MergeTolerance: scenelod.DefaultMaterialMergeTolerance,
		}

		for _, plan := range plans {
			variantScene, rep, err := scenevertex.AssembleKitbashVariant(spec, plan, assets, buildOpts)
			if err != nil {
				return fmt.Errorf("variant %d: %w", plan.Index, err)
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(variantScene.Built, nil)
			if err != nil {
				return fmt.Errorf("export variant %d: %w", plan.Index, err)
			}

			var targetPath string
			if batchMode {
				targetPath = filepath.Join(outDir, fmt.Sprintf("variant_%03d.glb", plan.Index))
			} else {
				targetPath = out
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(targetPath, glbBytes); err != nil {
				return err
			}

			uniqueSigs[rep.Signature] = true
			doc.Variants = append(doc.Variants, kitbashVariantOutput{
				File:                 targetPath,
				Bytes:                len(glbBytes),
				KitbashVariantReport: rep,
			})
		}

		doc.UniqueCombinations = len(uniqueSigs)
		if !batchMode && len(doc.Variants) == 1 {
			doc.File = doc.Variants[0].File
			doc.Bytes = doc.Variants[0].Bytes
		}

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if !batchMode && len(doc.Variants) == 1 {
				v := doc.Variants[0]
				palSuffix := ""
				if v.Palette != "" {
					palSuffix = fmt.Sprintf(", palette=%s", v.Palette)
				}
				fmt.Fprintf(w, "%s (%d bytes, %d tris, %d draw calls%s)\n",
					v.File, v.Bytes, v.Triangles, v.DrawCalls, palSuffix)
				return
			}
			fmt.Fprintf(w, "generated %d variants (%d unique) in %s\n",
				len(doc.Variants), doc.UniqueCombinations, outDir)
		})
	}
}
