package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MergeCommand = &cliassemble2.Command{
	Name:    "merge",
	Args:    "<a.glb> [more.glb...]",
	Summary: "Join one or more GLB assets into one optimized GLB with optional row/grid layout, PBR material deduplication, and draw-call batching by material",
	Define:  defineMerge,
}

type MergeResult struct {
	clicore.JSONResult
	Files []string `json:"files"`
	File  string   `json:"file,omitempty"`
	Bytes int      `json:"bytes,omitempty"`
	authormeshobservatory.MeshMergeReport
}

func defineMerge(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		layoutStr       string
		spacing         float64
		dedupMaterials  bool
		mergeByMaterial bool
		ground          bool
		center          bool
		dedupVerts      bool
		recompute       bool
		out             string
		asJSON          bool
	)

	fs.StringVar(&layoutStr, "layout", string(authormeshobservatory.MeshMergeLayoutOrigin), "placement `layout`: origin (keep world coords), row (+X lineup at y=0), or grid (square XZ grid at y=0)")
	fs.Float64Var(&spacing, "spacing", authormeshobservatory.DefaultMeshMergeSpacing, "gap in `metres` between bounding boxes for row and grid layouts (>= 0)")
	fs.BoolVar(&dedupMaterials, "dedup-materials", true, "deduplicate identical PBR materials (including embedded texture bytes) across inputs")
	fs.BoolVar(&mergeByMaterial, "merge-by-material", true, "merge compatible primitives sharing the same material into one draw call")
	fs.BoolVar(&ground, "ground", false, "snap the final combined mesh minY to y=0")
	fs.BoolVar(&center, "center", false, "center the final combined mesh X and Z around 0")
	fs.BoolVar(&dedupVerts, "dedup-verts", false, "weld the vertices of each merged primitive within 1e-5 metres whose normals, UVs, tangents and colours also match")
	fs.BoolVar(&recompute, "recompute-normals", false, "recompute smooth area-weighted vertex normals of each merged primitive")
	fs.StringVar(&out, "o", "", "output combined GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) < 1 {
			return clicore.Usagef("merge requires at least 1 input GLB file")
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("merge requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		layout, err := authormeshobservatory.ParseMeshMergeLayout(layoutStr)
		if err != nil {
			return clicore.Usagef("-layout: %v", err)
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 {
			return clicore.Usagef("-spacing must be finite and >= 0, got %v", spacing)
		}

		doc := MergeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "merge"},
			Files:      append([]string(nil), args...),
		}

		builts := make([]*scenemodel.Built, len(args))
		for i, inPath := range args {
			sc, ds, err := climesh.LoadMeshInput(inPath)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			builts[i] = sc.Built
		}

		opts := authormeshobservatory.MeshMergeOptions{
			Layout:           layout,
			Spacing:          spacing,
			HasSpacing:       visited["spacing"],
			DedupMaterials:   dedupMaterials,
			MergeByMaterial:  mergeByMaterial,
			Ground:           ground,
			Center:           center,
			DedupVerts:       dedupVerts,
			RecomputeNormals: recompute,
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
			fmt.Fprintf(a.Stdout,
				"%s (inputs=%d layout=%s, prims %d->%d, mats %d->%d, verts=%d tris=%d, %d bytes)\n",
				out,
				rep.Inputs, rep.Layout,
				rep.PrimitivesBefore, rep.PrimitivesAfter,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.VerticesTotal, rep.TrianglesTotal,
				len(outBytes),
			)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
