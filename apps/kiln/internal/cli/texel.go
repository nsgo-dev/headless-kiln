package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var texelCommand = &command{
	name:    "texel",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Audit, equalize, or scale UV island texel density (px/m) to a target resolution",
	define:  defineTexel,
}

type texelResult struct {
	result
	Input  string `json:"input"`
	File   string `json:"file,omitempty"`
	Format string `json:"format,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	Strict bool   `json:"strict,omitempty"`
	authormeshdecimate.TexelDensityReport
}

func defineTexel(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("texel takes one model or scene file, got %d arguments", len(args))
		}
		mode, err := authormeshdecimate.ParseTexelMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if texSize <= 0 {
			return usagef("-tex-size must be positive, got %d", texSize)
		}
		if math.IsNaN(target) || math.IsInf(target, 0) || target < 0 {
			return usagef("-target must be >= 0, got %v", target)
		}
		if math.IsNaN(tolerance) || math.IsInf(tolerance, 0) || tolerance < 0 || tolerance >= 1 {
			return usagef("-tolerance must be in [0, 1), got %v", tolerance)
		}
		if mode == authormeshdecimate.TexelModeSet && target <= 0 {
			return usagef("-mode set requires -target > 0")
		}
		if strict && mode != authormeshdecimate.TexelModeCheck {
			return usagef("-strict is only valid with -mode check")
		}
		if strict && target <= 0 {
			return usagef("-strict requires -target > 0")
		}
		if repack && mode == authormeshdecimate.TexelModeCheck {
			return usagef("-repack requires -mode equalize or -mode set")
		}

		modifying := mode == authormeshdecimate.TexelModeEqualize || mode == authormeshdecimate.TexelModeSet
		inPath := args[0]
		if modifying {
			if out == "" {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				if !isMeshModel(inPath) {
					stem = sceneBase(inPath)
				}
				out = filepath.Join("out", stem+"-texel.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o must end in .glb, got %q", out)
			}
		} else if out != "" {
			return usagef("-o requires -mode equalize or -mode set")
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc := texelResult{
			result: result{Version: jsonVersion, Command: "texel", Diagnostics: ds},
			Input:  inPath,
			Strict: strict,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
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
			if err := writeBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "glb"
			doc.Bytes = len(glbBytes)
		}

		if !asJSON {
			if doc.File != "" {
				fmt.Fprintln(a.stdout, doc.File)
			}
			fmt.Fprintf(a.stdout,
				"texel %s (%dpx): islands=%d (valid=%d), mean=%.1f min=%.1f median=%.1f max=%.1f px/m, variance=%.2fx, tris=%d (degen=%d, zero-uv=%d)\n",
				rep.Mode, rep.TexSize, rep.IslandCount, rep.ValidIslands,
				rep.MeanTD, rep.MinTD, rep.MedianTD, rep.MaxTD,
				rep.VarianceRatio, rep.TriangleCount, rep.DegenerateTriangles, rep.ZeroUVTriangles,
			)
			if target > 0 {
				fmt.Fprintf(a.stdout,
					"  target=%.1f px/m (±%.0f%%): on-target=%d under=%d over=%d passed=%v\n",
					target, tolerance*100, rep.OnTargetIslands, rep.UnderSampledIslands, rep.OverSampledIslands, rep.Passed,
				)
			}
			if rep.Before != nil {
				fmt.Fprintf(a.stdout,
					"  before: mean=%.1f min=%.1f max=%.1f px/m, variance=%.2fx\n",
					rep.Before.MeanTD, rep.Before.MinTD, rep.Before.MaxTD, rep.Before.VarianceRatio,
				)
			}
		}

		return a.finish(asJSON, &doc, &doc.result)
	}
}
