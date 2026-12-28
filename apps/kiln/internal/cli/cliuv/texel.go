package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var TexelCommand = &cliassemble2.Command{
	Name:    "texel",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Audit, equalize, or scale UV island texel density (px/m) to a target resolution, each island on its own where kiln uvfix -texel-density scales the whole layout by one factor",
	Define:  defineTexel,
}

type TexelResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	File   string `json:"file,omitempty"`
	Format string `json:"format,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	Strict bool   `json:"strict,omitempty"`
	authormeshdecimate.TexelDensityReport
}

func defineTexel(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr   string
		texSize   int
		target    float64
		tolerance float64
		strict    bool
		repack    bool
		out       string
		asJSON    bool
	)
	fs.StringVar(&modeStr, "mode", string(authormeshdecimate.TexelModeCheck), "texel density `mode`: check, equalize or set")
	fs.IntVar(&texSize, "tex-size", authormeshdecimate.DefaultTexelTexSize, "reference texture `pixels` per side (e.g. 512, 1024, 2048, 4096)")
	fs.Float64Var(&target, "target", 0, "target texel density in `px/m` (required for -mode set and -strict)")
	fs.Float64Var(&tolerance, "tolerance", authormeshdecimate.DefaultTexelTolerance, "relative `tolerance` in [0, 1) around -target (default 0.2 = ±20%)")
	fs.BoolVar(&strict, "strict", false, "in -mode check with -target > 0, exit non-zero if any non-degenerate island is outside -tolerance")
	fs.BoolVar(&repack, "repack", false, "with -mode equalize or set, translate scaled islands into a non-overlapping shelf layout without changing their texel density")
	fs.StringVar(&out, "o", "", "output GLB `file` for -mode equalize or set (default out/<name>-texel.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("texel takes one model or scene file, got %d arguments", len(args))
		}
		mode, err := authormeshdecimate.ParseTexelMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if texSize <= 0 {
			return clicore.Usagef("-tex-size must be positive, got %d", texSize)
		}
		if math.IsNaN(target) || math.IsInf(target, 0) || target < 0 {
			return clicore.Usagef("-target must be >= 0, got %v", target)
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 || tolerance >= 1 {
			return clicore.Usagef("-tolerance must be in [0, 1), got %v", tolerance)
		}
		if mode == authormeshdecimate.TexelModeSet && target <= 0 {
			return clicore.Usagef("-mode set requires -target > 0")
		}
		if strict && mode != authormeshdecimate.TexelModeCheck {
			return clicore.Usagef("-strict is only valid with -mode check")
		}
		if strict && target <= 0 {
			return clicore.Usagef("-strict requires -target > 0")
		}
		if repack && mode == authormeshdecimate.TexelModeCheck {
			return clicore.Usagef("-repack requires -mode equalize or -mode set")
		}

		modifying := mode == authormeshdecimate.TexelModeEqualize || mode == authormeshdecimate.TexelModeSet
		inPath := args[0]
		if modifying {
			if out == "" {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				if !clicore.IsMeshModel(inPath) {
					stem = clicore.SceneBase(inPath)
				}
				out = filepath.Join("out", stem+"-texel.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
		} else if out != "" {
			return clicore.Usagef("-o requires -mode equalize or -mode set")
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc := TexelResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texel", Diagnostics: ds},
			Input:      inPath,
			Strict:     strict,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authormeshdecimate.ProcessBuiltTexelDensity(sc.Built, authormeshdecimate.TexelDensityOptions{
			Mode:      mode,
			TexSize:   texSize,
			Target:    target,
			Tolerance: tolerance,
			Repack:    repack,
		})
		if err != nil {
			return err
		}
		doc.TexelDensityReport = rep
		doc.Diagnostics = append(doc.Diagnostics, sceneuvsets.Diagnostics(inPath, rep.Left)...)

		if strict && !rep.Passed {
			doc.Error = fmt.Sprintf(
				"texel density check failed: %d under-sampled, %d over-sampled island(s) outside %.1f px/m ±%.0f%%",
				rep.UnderSampledIslands, rep.OverSampledIslands, target, tolerance*100,
			)
		}

		if modifying {
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("texel export: %w", err)
			}
			if err := WriteBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "glb"
			doc.Bytes = len(glbBytes)
		}

		if !asJSON {
			if doc.File != "" {
				fmt.Fprintln(a.Stdout, doc.File)
			}
			fmt.Fprintf(a.Stdout,
				"texel %s (%dpx): islands=%d (valid=%d), mean=%.1f min=%.1f median=%.1f max=%.1f px/m, variance=%.2fx, tris=%d (degen=%d, zero-uv=%d)\n",
				rep.Mode, rep.TexSize, rep.IslandCount, rep.ValidIslands,
				rep.MeanTD, rep.MinTD, rep.MedianTD, rep.MaxTD,
				rep.VarianceRatio, rep.TriangleCount, rep.DegenerateTriangles, rep.ZeroUVTriangles,
			)
			if target > 0 {
				fmt.Fprintf(a.Stdout,
					"  target=%.1f px/m (±%.0f%%): on-target=%d under=%d over=%d passed=%v\n",
					target, tolerance*100, rep.OnTargetIslands, rep.UnderSampledIslands, rep.OverSampledIslands, rep.Passed,
				)
			}
			if rep.Before != nil {
				fmt.Fprintf(a.Stdout,
					"  before: mean=%.1f min=%.1f max=%.1f px/m, variance=%.2fx\n",
					rep.Before.MeanTD, rep.Before.MinTD, rep.Before.MaxTD, rep.Before.VarianceRatio,
				)
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
