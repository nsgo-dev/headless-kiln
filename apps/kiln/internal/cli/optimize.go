package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
)

var optimizeCommand = &command{
	name:    "optimize",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Optimize mesh triangle order for GPU vertex cache (Forsyth), overdraw and vertex-fetch locality, stripping degenerates and reporting ACMR/ATVR",
	define:  defineOptimize,
}

type optimizeResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenemesh.OptimizeReport
}

func defineOptimize(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		cacheSize int
		dedup     bool
		overdraw  float64
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-optimized.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.IntVar(&cacheSize, "cache-size", scenemesh.DefaultOptimizeCacheSize, fmt.Sprintf("FIFO post-transform vertex cache size `N` for ACMR/ATVR reporting (1-%d)", scenemesh.MaxOptimizeCacheSize))
	fs.BoolVar(&dedup, "dedup", false, "merge vertices whose position, normal, tangent, UV, color, skin and morph deltas match exactly before reordering")
	fs.Float64Var(&overdraw, "overdraw", 0, fmt.Sprintf("after cache ordering, draw triangle clusters outside-in to cut pixel overdraw, letting ACMR grow by up to `factor` (1-%g, typically %g; 0 disables)", scenemesh.MaxOverdrawThreshold, scenemesh.DefaultOverdrawThreshold))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("optimize takes one model or scene file, got %d arguments", len(args))
		}
		if cacheSize < 1 || cacheSize > scenemesh.MaxOptimizeCacheSize {
			return usagef("-cache-size must be between 1 and %d, got %d", scenemesh.MaxOptimizeCacheSize, cacheSize)
		}
		if overdraw != 0 && (overdraw < 1 || overdraw > scenemesh.MaxOverdrawThreshold) {
			return usagef("-overdraw must be 0 or between 1 and %g, got %g", scenemesh.MaxOverdrawThreshold, overdraw)
		}
		inPath := args[0]

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-optimized.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := optimizeResult{
			result: result{Version: jsonVersion, Command: "optimize"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep := scenemesh.OptimizeBuilt(sc.Built, scenemesh.OptimizeOptions{
			CacheSize:         cacheSize,
			Dedup:             dedup,
			OverdrawThreshold: overdraw,
		})
		doc.OptimizeReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			od := ""
			if rep.Overdraw != nil {
				od = fmt.Sprintf(", overdraw %.4f->%.4f", rep.Overdraw.Before.Overdraw, rep.Overdraw.After.Overdraw)
			}
			fmt.Fprintf(a.stdout, "%s (acmr %.4f->%.4f, atvr %.4f->%.4f%s, verts %d->%d, tris %d->%d, %d bytes)\n",
				out, rep.Before.ACMR, rep.After.ACMR, rep.Before.ATVR, rep.After.ATVR, od,
				rep.Before.Vertices, rep.After.Vertices, rep.Before.Triangles, rep.After.Triangles, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
