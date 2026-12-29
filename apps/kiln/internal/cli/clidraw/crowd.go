package clidraw

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var CrowdCommand = &cliassemble2.Command{
	Name:    "crowd",
	Args:    "<model.glb>",
	Summary: "Generate deterministic NPC and prop crowd variants with material/palette shifts, per distinct colour on a vertex-coloured model, grounded proportion jitter, optional node toggling and a shared-rig crowd.json manifest",
	Define:  defineCrowd,
}

type CrowdResult struct {
	clicore.JSONResult
	Input              string                           `json:"input"`
	OutDir             string                           `json:"outDir"`
	Manifest           string                           `json:"manifest"`
	Count              int                              `json:"count"`
	Seed               int64                            `json:"seed"`
	Palette            string                           `json:"palette,omitempty"`
	LockMaterials      []string                         `json:"lockMaterials,omitempty"`
	OptionalNodes      []string                         `json:"optionalNodes,omitempty"`
	HeightRange        authorcrowd.CrowdRange           `json:"heightRange"`
	WidthRange         authorcrowd.CrowdRange           `json:"widthRange"`
	SharedSkeletonHash string                           `json:"sharedSkeletonHash,omitempty"`
	SkeletonBoneCount  int                              `json:"skeletonBoneCount,omitempty"`
	Variants           []authorcrowd.CrowdVariantRecord `json:"variants"`
}

func defineCrowd(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		count          int
		seed           int64
		outDir         string
		hueJitter      float64
		satJitter      float64
		valJitter      float64
		roughJitter    float64
		metalJitter    float64
		paletteStr     string
		lockMaterials  string
		heightRangeStr string
		widthRangeStr  string
		optionalNodes  string
		optionalChance float64
		asJSON         bool
	)
	fs.IntVar(&count, "count", authorcrowd.DefaultCrowdCount, "number `N` of deterministic variants to generate (>= 1)")
	fs.Int64Var(&seed, "seed", authorcrowd.DefaultCrowdSeed, "deterministic PRNG `seed`")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for variant_000.glb.. and crowd.json (default out/<name>-crowd)")
	fs.Float64Var(&hueJitter, "hue-jitter", authorcrowd.DefaultCrowdHueJitterDeg, "max +/- HSV hue shift in `degrees` (0-180)")
	fs.Float64Var(&satJitter, "sat-jitter", authorcrowd.DefaultCrowdSatJitter, "max +/- HSV saturation `delta` (0-1)")
	fs.Float64Var(&valJitter, "val-jitter", authorcrowd.DefaultCrowdValJitter, "max +/- HSV value `delta` (0-1)")
	fs.Float64Var(&roughJitter, "rough-jitter", authorcrowd.DefaultCrowdRoughJitter, "max +/- PBR roughness `delta` (0-1)")
	fs.Float64Var(&metalJitter, "metal-jitter", authorcrowd.DefaultCrowdMetalJitter, "max +/- PBR metallic `delta` (0-1)")
	fs.StringVar(&paletteStr, "palette", "", "named faction `palette` ("+strings.Join(authorcrowd.CrowdPalettes, "|")+")")
	fs.StringVar(&lockMaterials, "lock-materials", "", "comma-separated material `names` or globs to keep untouched (such as \"skin,eyes\"), or #rrggbb for one colour of a vertex-coloured model, which has its skin and clothes in one material (crowd prints them)")
	fs.StringVar(&heightRangeStr, "height-range", "0.92,1.08", "uniform height scale `min,max` (feet stay grounded at y=0)")
	fs.StringVar(&widthRangeStr, "width-range", "0.94,1.06", "width/bulk XZ scale `min,max`")
	fs.StringVar(&optionalNodes, "optional-nodes", "", "comma-separated optional node `names` or globs to toggle per variant (such as \"hat,cape,backpack\")")
	fs.Float64Var(&optionalChance, "optional-chance", authorcrowd.DefaultCrowdOptionalChance, "probability `p` (0-1) that each matched optional node subtree is kept")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("crowd takes one .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("crowd takes a .glb file, got %q", inPath)
		}
		if count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}
		if math.IsNaN(hueJitter) || math.IsInf(hueJitter, 0) || hueJitter < 0 || hueJitter > 180 {
			return clicore.Usagef("-hue-jitter must be in [0, 180], got %v", hueJitter)
		}
		if math.IsNaN(satJitter) || math.IsInf(satJitter, 0) || satJitter < 0 || satJitter > 1 {
			return clicore.Usagef("-sat-jitter must be in [0, 1], got %v", satJitter)
		}
		if math.IsNaN(valJitter) || math.IsInf(valJitter, 0) || valJitter < 0 || valJitter > 1 {
			return clicore.Usagef("-val-jitter must be in [0, 1], got %v", valJitter)
		}
		if math.IsNaN(roughJitter) || math.IsInf(roughJitter, 0) || roughJitter < 0 || roughJitter > 1 {
			return clicore.Usagef("-rough-jitter must be in [0, 1], got %v", roughJitter)
		}
		if math.IsNaN(metalJitter) || math.IsInf(metalJitter, 0) || metalJitter < 0 || metalJitter > 1 {
			return clicore.Usagef("-metal-jitter must be in [0, 1], got %v", metalJitter)
		}
		if math.IsNaN(optionalChance) || math.IsInf(optionalChance, 0) || optionalChance < 0 || optionalChance > 1 {
			return clicore.Usagef("-optional-chance must be in [0, 1], got %v", optionalChance)
		}

		palette, err := authorcrowd.ParseCrowdPalette(paletteStr)
		if err != nil {
			return clicore.Usagef("-palette: %v", err)
		}
		heightRange, err := authorcrowd.ParseCrowdRange(heightRangeStr)
		if err != nil {
			return clicore.Usagef("-height-range: %v", err)
		}
		widthRange, err := authorcrowd.ParseCrowdRange(widthRangeStr)
		if err != nil {
			return clicore.Usagef("-width-range: %v", err)
		}

		locks := authorcrowd.ParseCrowdList(lockMaterials)
		if err := authorcrowd.CheckCrowdLocks(locks); err != nil {
			return clicore.Usagef("-lock-materials: %v", err)
		}

		if outDir == "" {
			stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			outDir = filepath.Join("out", stem+"-crowd")
		}

		srcGLB, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}

		manifest, artifacts, err := authorcrowd.GenerateCrowdVariants(srcGLB, filepath.Base(inPath), authorcrowd.CrowdOptions{
			Count:             count,
			Seed:              seed,
			HueJitterDeg:      hueJitter,
			SatJitter:         satJitter,
			ValJitter:         valJitter,
			RoughJitter:       roughJitter,
			MetalJitter:       metalJitter,
			Palette:           palette,
			LockMaterials:     locks,
			HeightRange:       heightRange,
			WidthRange:        widthRange,
			OptionalNodes:     authorcrowd.ParseCrowdList(optionalNodes),
			OptionalChance:    optionalChance,
			HasOptionalChance: true,
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for _, art := range artifacts {
			targetPath := filepath.Join(outDir, art.Record.Filename)
			if err := mediaexr.WriteFile(targetPath, art.GLB); err != nil {
				return err
			}
		}

		manifestPath := filepath.Join(outDir, "crowd.json")
		manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return err
		}
		manifestBytes = append(manifestBytes, '\n')
		if err := mediaexr.WriteFile(manifestPath, manifestBytes); err != nil {
			return err
		}

		doc := CrowdResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "crowd",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:              inPath,
			OutDir:             outDir,
			Manifest:           manifestPath,
			Count:              manifest.Count,
			Seed:               manifest.Seed,
			Palette:            manifest.Palette,
			LockMaterials:      manifest.LockMaterials,
			OptionalNodes:      manifest.OptionalNodes,
			HeightRange:        manifest.HeightRange,
			WidthRange:         manifest.WidthRange,
			SharedSkeletonHash: manifest.SharedSkeletonHash,
			SkeletonBoneCount:  manifest.SkeletonBoneCount,
			Variants:           manifest.Variants,
		}

		if len(manifest.Variants) > 0 {
			for _, m := range manifest.Variants[0].Materials {
				if m.VertexColorsKept != "" {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCrowdColorsKept, Stage: diag.StageMesh, File: inPath,
						Message: fmt.Sprintf("the vertex colours of material %q are the same in every variant: %s", m.Name, m.VertexColorsKept),
						Fix:     "write the model uncompressed first, or name the material in -lock-materials to keep it as it is"})
				}
			}
		}
		for _, l := range manifest.UnmatchedColorLocks() {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeCrowdLockUnmatched, Stage: diag.StageMesh, File: inPath,
				Message: fmt.Sprintf("-lock-materials %s is none of the model's vertex colours, so it locks nothing", l),
				Fix:     "use one of the vertex colours crowd prints and writes to crowd.json"})
		}

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			palSuffix := ""
			if manifest.Palette != "" {
				palSuffix = fmt.Sprintf(", palette=%s", manifest.Palette)
			}
			rigSuffix := ""
			if manifest.SharedSkeletonHash != "" {
				rigSuffix = fmt.Sprintf(", rig=%s (%d bones)", manifest.SharedSkeletonHash, manifest.SkeletonBoneCount)
			}
			fmt.Fprintf(w, "generated %d crowd variants in %s (manifest: %s%s%s)\n",
				manifest.Count, outDir, manifestPath, palSuffix, rigSuffix)
			if len(manifest.Variants) == 0 {
				return
			}
			for _, m := range manifest.Variants[0].Materials {
				if len(m.VertexColors) == 0 {
					continue
				}
				colors := make([]string, len(m.VertexColors))
				for i, c := range m.VertexColors {
					colors[i] = fmt.Sprintf("%s %.0f%%", c.From, c.Share*100)
					if c.Locked {
						colors[i] += " locked"
					}
				}
				fmt.Fprintf(w, "  vertex colours of %s: %s\n", m.Name, strings.Join(colors, ", "))
			}
		})
	}
}
