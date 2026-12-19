package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

var mergeCommand = &command{
	name:    "merge",
	args:    "<a.glb> <b.glb> [more.glb...]",
	summary: "Join two or more GLB assets into one optimized GLB with optional row/grid layout, PBR material deduplication, and draw-call batching by material",
	define:  defineMerge,
}

type mergeResult struct {
	result
	Files []string `json:"files"`
	File  string   `json:"file,omitempty"`
	Bytes int      `json:"bytes,omitempty"`
	authormeshobservatory.MeshMergeReport
}

func defineMerge(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		layoutStr       string
		spacing         float64
		dedupMaterials  bool
		mergeByMaterial bool
		ground          bool
		center          bool
		out             string
		asJSON          bool
	)

	fs.StringVar(&layoutStr, "layout", string(authormeshobservatory.MeshMergeLayoutOrigin), "placement `layout`: origin (keep world coords), row (+X lineup at y=0), or grid (square XZ grid at y=0)")
	fs.Float64Var(&spacing, "spacing", authormeshobservatory.DefaultMeshMergeSpacing, "gap in `metres` between bounding boxes for row and grid layouts (>= 0)")
	fs.BoolVar(&dedupMaterials, "dedup-materials", true, "deduplicate identical PBR materials (including embedded texture bytes) across inputs")
	fs.BoolVar(&mergeByMaterial, "merge-by-material", true, "merge compatible primitives sharing the same material into one draw call")
	fs.BoolVar(&ground, "ground", false, "snap the final combined mesh minY to y=0")
	fs.BoolVar(&center, "center", false, "center the final combined mesh X and Z around 0")
	fs.StringVar(&out, "o", "", "output combined GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 2 {
			return usagef("merge requires at least 2 input GLB files, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("merge requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		layout, err := authormeshobservatory.ParseMeshMergeLayout(layoutStr)
		if err != nil {
			return usagef("-layout: %v", err)
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 {
			return usagef("-spacing must be finite and >= 0, got %v", spacing)
		}

		doc := mergeResult{
			result: result{Version: jsonVersion, Command: "merge"},
			Files:  append([]string(nil), args...),
		}

		builts := make([]*scenemodel.Built, len(args))
		for i, inPath := range args {
			sc, ds, err := loadMeshInput(inPath)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			builts[i] = sc.Built
		}

		opts := authormeshobservatory.MeshMergeOptions{
			Layout:          layout,
			Spacing:         spacing,
			HasSpacing:      visited["spacing"],
			DedupMaterials:  dedupMaterials,
			MergeByMaterial: mergeByMaterial,
			Ground:          ground,
			Center:          center,
		}

		merged, rep, err := authormeshobservatory.MergeBuiltMeshes(builts, opts)
		if err != nil {
			return err
		}

		outBytes, _, err := sceneexportglb.ExportGLB(merged, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.MeshMergeReport = rep

		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (inputs=%d layout=%s, prims %d->%d, mats %d->%d, verts=%d tris=%d, %d bytes)\n",
				out,
				rep.Inputs, rep.Layout,
				rep.PrimitivesBefore, rep.PrimitivesAfter,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.VerticesTotal, rep.TrianglesTotal,
				len(outBytes),
			)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
