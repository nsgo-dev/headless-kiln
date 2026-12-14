package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var lodgenCommand = &command{
	name:    "lodgen",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Generate a calibrated, GPU-optimized game-engine LOD chain with surface deviation error and screen-size transition thresholds",
	define:  defineLODGen,
}

type lodgenResult struct {
	result
	Input                string                    `json:"input"`
	Preset               string                    `json:"preset,omitempty"`
	OutDir               string                    `json:"outDir,omitempty"`
	Manifest             string                    `json:"manifest,omitempty"`
	CombinedFile         string                    `json:"combinedFile,omitempty"`
	CombinedBytes        int                       `json:"combinedBytes,omitempty"`
	BoundingSphereRadius float64                   `json:"boundingSphereRadius"`
	BoundingDiagonal     float64                   `json:"boundingDiagonal"`
	Levels               []scene.LODGenLevelReport `json:"levels"`
}

type lodgenManifest struct {
	Version              int                       `json:"version"`
	Input                string                    `json:"input"`
	Preset               string                    `json:"preset,omitempty"`
	BoundingSphereRadius float64                   `json:"boundingSphereRadius"`
	BoundingDiagonal     float64                   `json:"boundingDiagonal"`
	Levels               []scene.LODGenLevelReport `json:"levels"`
}

func defineLODGen(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir     string
		outFile    string
		preset     string
		ratiosSpec string
		maxError   float64
		cacheSize  int
		pixelError float64
		asJSON     bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for per-level <stem>_LOD<n>.glb files and lods.json manifest (default out/<stem>-lods when -o is unset)")
	fs.StringVar(&outFile, "o", "", "combined multi-LOD output `file` ending in .glb containing <name>_LOD0, <name>_LOD1, ...")
	fs.StringVar(&preset, "preset", scene.LODPresetProp, "LOD ratio preset `name` (hero, prop, foliage or mobile); ignored when -ratios is set")
	fs.StringVar(&ratiosSpec, "ratios", "", "explicit comma-separated decreasing triangle `ratios` in (0, 1], such as 1.0,0.5,0.25,0.1")
	fs.Float64Var(&maxError, "max-error", 0, "optional QEM simplification error `bound` (0 disables)")
	fs.IntVar(&cacheSize, "cache-size", scene.DefaultOptimizeCacheSize, fmt.Sprintf("FIFO post-transform vertex cache size `N` for ACMR/ATVR reporting (1-%d)", scene.MaxOptimizeCacheSize))
	fs.Float64Var(&pixelError, "pixel-error", scene.DefaultLODPixelError, "screen-space geometric error `pixels` at 1080p used to calibrate screenSize thresholds")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("lodgen takes one model or scene file, got %d arguments", len(args))
		}
		if cacheSize < 1 || cacheSize > scene.MaxOptimizeCacheSize {
			return usagef("-cache-size must be between 1 and %d, got %d", scene.MaxOptimizeCacheSize, cacheSize)
		}
		if math.IsNaN(maxError) || math.IsInf(maxError, 0) || maxError < 0 {
			return usagef("-max-error must be >= 0, got %v", maxError)
		}
		if math.IsNaN(pixelError) || math.IsInf(pixelError, 0) || pixelError <= 0 {
			return usagef("-pixel-error must be > 0, got %v", pixelError)
		}

		var ratios []float64
		if strings.TrimSpace(ratiosSpec) != "" {
			var err error
			ratios, err = parseLODGenRatios(ratiosSpec)
			if err != nil {
				return err
			}
		} else {
			if _, err := scene.LODGenPresetRatios(preset); err != nil {
				return usagef("%v", err)
			}
		}

		if outFile != "" && !strings.EqualFold(filepath.Ext(outFile), ".glb") {
			return usagef("-o %q must end with .glb", outFile)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if outDir == "" && outFile == "" {
			outDir = filepath.Join("out", stem+"-lods")
		}

		doc := lodgenResult{
			result: result{Version: jsonVersion, Command: "lodgen"},
			Input:  inPath,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		chain, err := scene.BuildLODChain(context.Background(), sc.Built, scene.LODGenOptions{
			Preset:              preset,
			Ratios:              ratios,
			MaxError:            float32(maxError),
			CacheSize:           cacheSize,
			PixelErrorTolerance: pixelError,
		})
		if err != nil {
			return err
		}

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scene.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		doc.Preset = chain.Preset
		doc.BoundingSphereRadius = chain.BoundingSphereRadius
		doc.BoundingDiagonal = chain.BoundingDiagonal
		doc.Levels = make([]scene.LODGenLevelReport, len(chain.Reports))
		copy(doc.Levels, chain.Reports)

		if outDir != "" {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			manifestLevels := make([]scene.LODGenLevelReport, len(chain.Levels))
			for i, lv := range chain.Levels {
				glbBytes, err := scene.ExportLODLevelGLB(sc.Built, lv, modelAnims)
				if err != nil {
					return fmt.Errorf("export LOD%d: %w", i, err)
				}
				baseName := fmt.Sprintf("%s_LOD%d.glb", stem, i)
				levelPath := filepath.Join(outDir, baseName)
				if err := media.WriteFile(levelPath, glbBytes); err != nil {
					return err
				}
				doc.Levels[i].File = levelPath
				manifestLevels[i] = doc.Levels[i]
				manifestLevels[i].File = filepath.ToSlash(baseName)
			}

			manifest := lodgenManifest{
				Version:              jsonVersion,
				Input:                inPath,
				Preset:               chain.Preset,
				BoundingSphereRadius: chain.BoundingSphereRadius,
				BoundingDiagonal:     chain.BoundingDiagonal,
				Levels:               manifestLevels,
			}
			manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return err
			}
			manifestPath := filepath.Join(outDir, "lods.json")
			if err := media.WriteFile(manifestPath, append(manifestBytes, '\n')); err != nil {
				return err
			}
			doc.OutDir = outDir
			doc.Manifest = manifestPath
		}

		if outFile != "" {
			combinedBytes, sib, err := scene.ExportCombinedLODGLB(sc.Built, chain, modelAnims)
			if err != nil {
				return fmt.Errorf("export combined LODs: %w", err)
			}
			doc.Diagnostics = append(doc.Diagnostics, lodSiblingDiagnostics(outFile, sib)...)
			if err := os.MkdirAll(filepath.Dir(outFile), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(outFile, combinedBytes); err != nil {
				return err
			}
			doc.CombinedFile = outFile
			doc.CombinedBytes = len(combinedBytes)
			if outDir == "" {
				for i := range doc.Levels {
					doc.Levels[i].File = outFile
				}
			}
		}

		if !asJSON {
			for _, lv := range doc.Levels {
				fmt.Fprintf(a.stdout, "LOD%d (ratio %.2f): %d tris, %d verts, acmr %.4f, maxErr %.6f, meanErr %.6f, screenSize %.4f\n",
					lv.Level, lv.Ratio, lv.Triangles, lv.Vertices, lv.ACMR, lv.MaxError, lv.MeanError, lv.ScreenSize)
			}
			if doc.Manifest != "" {
				fmt.Fprintf(a.stdout, "%s\n", doc.Manifest)
			}
			if doc.CombinedFile != "" {
				fmt.Fprintf(a.stdout, "%s (%d bytes)\n", doc.CombinedFile, doc.CombinedBytes)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func parseLODGenRatios(s string) ([]float64, error) {
	var out []float64
	for _, raw := range strings.Split(s, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, usagef("-ratios value %q must be in (0, 1]", tok)
		}
		if n := len(out); n > 0 && v >= out[n-1] {
			return nil, usagef("-ratios must strictly decrease from finest to coarsest, got %g after %g", v, out[n-1])
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, usagef("-ratios must list at least one ratio in (0, 1]")
	}
	return out, nil
}
