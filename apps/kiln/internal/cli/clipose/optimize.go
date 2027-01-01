package clipose

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var OptimizeCommand = &cliassemble2.Command{
	Name:    "optimize",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Optimize mesh triangle order for GPU vertex cache (Forsyth), overdraw and vertex-fetch locality, stripping degenerates and reporting ACMR/ATVR",
	Define:  defineOptimize,
}

type OptimizeResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scenemesh.OptimizeReport
}

func defineOptimize(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		cacheSize int
		dedup     bool
		overdraw  float64
		cache     bool
		fetch     bool
		tune      bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-optimized.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.IntVar(&cacheSize, "cache-size", scenemesh.DefaultOptimizeCacheSize, fmt.Sprintf("FIFO post-transform vertex cache size `N` for ACMR/ATVR reporting (1-%d)", scenemesh.MaxOptimizeCacheSize))
	fs.BoolVar(&dedup, "dedup", false, "merge vertices whose position, normal, tangent, UV, color, skin and morph deltas match exactly before reordering")
	fs.Float64Var(&overdraw, "overdraw", 0, fmt.Sprintf("after cache ordering, draw triangle clusters outside-in to cut pixel overdraw, letting ACMR grow by up to `factor` (1-%g, typically %g; 0 disables)", scenemesh.MaxOverdrawThreshold, scenemesh.DefaultOverdrawThreshold))
	fs.BoolVar(&cache, "cache", true, "reorder triangles for the post-transform vertex cache with Tom Forsyth's linear-speed algorithm")
	fs.BoolVar(&tune, "tune-cache", false, fmt.Sprintf("order triangles for a cache of -cache-size entries (%d-%d) rather than Forsyth's standard 32", scenemesh.MinTunedCacheSize, scenemesh.MaxTunedCacheSize))
	fs.BoolVar(&fetch, "fetch", true, "reorder vertices by first use for sequential vertex-fetch reads")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("optimize takes one model or scene file, got %d arguments", len(args))
		}
		if cacheSize < 1 || cacheSize > scenemesh.MaxOptimizeCacheSize {
			return clicore.Usagef("-cache-size must be between 1 and %d, got %d", scenemesh.MaxOptimizeCacheSize, cacheSize)
		}
		if overdraw != 0 && (overdraw < 1 || overdraw > scenemesh.MaxOverdrawThreshold) {
			return clicore.Usagef("-overdraw must be 0 or between 1 and %g, got %g", scenemesh.MaxOverdrawThreshold, overdraw)
		}
		if !cache && (tune || overdraw != 0) {
			return clicore.Usagef("-tune-cache and -overdraw order triangles, so they need -cache")
		}
		if tune && (cacheSize < scenemesh.MinTunedCacheSize || cacheSize > scenemesh.MaxTunedCacheSize) {
			return clicore.Usagef("-tune-cache needs -cache-size between %d and %d, got %d", scenemesh.MinTunedCacheSize, scenemesh.MaxTunedCacheSize, cacheSize)
		}
		inPath := args[0]

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-optimized.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := OptimizeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "optimize"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep := scenemesh.OptimizeBuilt(sc.Built, scenemesh.OptimizeOptions{
			CacheSize:         cacheSize,
			Dedup:             dedup,
			OverdrawThreshold: overdraw,
			SkipCacheOrder:    !cache,
			SkipFetchOrder:    !fetch,
			TuneCache:         tune,
			Keep:              func(p *scenemodel.Part) bool { return furcoat.Shells(p) > 0 },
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
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			od := ""
			if rep.Overdraw != nil {
				od = fmt.Sprintf(", overdraw %.4f->%.4f", rep.Overdraw.Before.Overdraw, rep.Overdraw.After.Overdraw)
			}
			fmt.Fprintf(a.Stdout, "%s (acmr %.4f->%.4f, atvr %.4f->%.4f%s, verts %d->%d, tris %d->%d, %d bytes)\n",
				out, rep.Before.ACMR, rep.After.ACMR, rep.Before.ATVR, rep.After.ATVR, od,
				rep.Before.Vertices, rep.After.Vertices, rep.Before.Triangles, rep.After.Triangles, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
