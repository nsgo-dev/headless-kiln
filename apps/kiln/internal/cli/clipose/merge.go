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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MergeCommand = &cliassemble2.Command{
	Name:    "merge",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml> [more...]",
	Summary: "Join GLB models into one, stacked, in a row, grid or circle or where they are, as one static mesh with a draw call per material, or with -keep-parts keeping their nodes, part names and skins; for one model's draw calls use kiln glbopt, and to put a weapon in an animated character's hand kiln socket -attach, which keeps its clips",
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
		alignStr        string
		cols            int
		radius          float64
		spacing         float64
		dedupMaterials  bool
		mergeByMaterial bool
		ground          bool
		center          bool
		dedupVerts      bool
		recompute       bool
		out             string
		keepParts       bool
		asJSON          bool
	)

	fs.StringVar(&layoutStr, "layout", string(authormeshobservatory.MeshMergeLayoutOrigin), "placement `layout`: origin (keep world coords), row (+X lineup at y=0), row-z (+Z lineup at y=0), stack-y (each input standing on the one before it, the first at y=0), grid (XZ grid at y=0) or circle (ring around the origin at y=0)")
	fs.Float64Var(&spacing, "spacing", authormeshobservatory.DefaultMeshMergeSpacing, "gap in `metres` between bounding boxes for every layout but origin (>= 0; stack-y defaults to 0, so its inputs touch)")
	fs.StringVar(&alignStr, "align", string(authormeshobservatory.MeshMergeAlignCenter), "`side` of the bounding boxes the row, row-z, stack-y and grid layouts line up across their direction: center, min or max")
	fs.IntVar(&cols, "cols", 0, "`columns` of the grid layout (0 makes it square)")
	fs.Float64Var(&radius, "radius", 0, "ring radius in `metres` of the circle layout (0 fits the widest input, -spacing apart)")
	fs.BoolVar(&dedupMaterials, "dedup-materials", true, "deduplicate identical PBR materials (including embedded texture bytes) across inputs")
	fs.BoolVar(&mergeByMaterial, "merge-by-material", true, "merge compatible primitives sharing the same material into one draw call")
	fs.BoolVar(&keepParts, "keep-parts", false, "keep each input's nodes, part and material names and skins under a node named after its file, instead of baking them into one static mesh; it leaves the materials and parts as they are unless you also give -dedup-materials, or -merge-by-material, which joins the rigid parts that share a material")
	fs.BoolVar(&ground, "ground", false, "snap the final combined mesh minY to y=0")
	fs.BoolVar(&center, "center", false, "center the final combined mesh X and Z around 0")
	fs.BoolVar(&dedupVerts, "dedup-verts", false, "weld the vertices of each merged primitive within 1e-5 metres whose normals, UVs, tangents and colours also match")
	fs.BoolVar(&recompute, "recalc-normals", false, "recompute smooth area-weighted vertex normals of each merged primitive")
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
		align, err := authormeshobservatory.ParseMeshMergeAlign(alignStr)
		if err != nil {
			return clicore.Usagef("-align: %v", err)
		}
		if visited["align"] && (layout == authormeshobservatory.MeshMergeLayoutOrigin || layout == authormeshobservatory.MeshMergeLayoutCircle) {
			return clicore.Usagef("-align applies only to -layout row, row-z, stack-y and grid")
		}
		if cols < 0 {
			return clicore.Usagef("-cols must be >= 0, got %d", cols)
		}
		if visited["cols"] && layout != authormeshobservatory.MeshMergeLayoutGrid {
			return clicore.Usagef("-cols applies only to -layout grid")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if visited["radius"] && layout != authormeshobservatory.MeshMergeLayoutCircle {
			return clicore.Usagef("-radius applies only to -layout circle")
		}
		if layout == authormeshobservatory.MeshMergeLayoutStackY && !visited["spacing"] {
			spacing = 0
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0 {
			return clicore.Usagef("-spacing must be finite and >= 0, got %v", spacing)
		}

		if keepParts {
			if len(args) < 2 {
				return clicore.Usagef("merge -keep-parts requires at least 2 input GLB files")
			}
			for _, name := range []string{"dedup-verts", "recalc-normals"} {
				if visited[name] {
					return clicore.Usagef("-%s changes the merged mesh, which -keep-parts does not make", name)
				}
			}
			mergeByMaterial = mergeByMaterial && visited["merge-by-material"]
			dedupMaterials = dedupMaterials && visited["dedup-materials"]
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
			if rig := scenefbx.ModelRig(sc.Built); keepParts {
				doc.Diagnostics = append(doc.Diagnostics, scenefbx.Rig{Clips: rig.Clips}.Dropped(inPath, "merge -keep-parts", "to add a model to an animated one and keep its clips, use kiln socket -attach")...)
			} else {
				doc.Diagnostics = append(doc.Diagnostics, rig.Dropped(inPath, "merge", "add -keep-parts to keep skins, or use kiln socket -attach to add a model to a rigged one and keep its clips too")...)
				if hidden := clibakemaps.HiddenNodes(sc); len(hidden) > 0 {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeModelDroppedContent, Stage: diag.StageExport, File: inPath,
						Message: "merge joins what is drawn and drops the hidden nodes " + strings.Join(hidden, ", "),
						Fix:     "show the nodes before merging, or remove them if the model does not need them"})
				}
			}
			builts[i] = sc.Built
		}

		opts := authormeshobservatory.MeshMergeOptions{
			Layout:           layout,
			Align:            align,
			Cols:             cols,
			Radius:           radius,
			Spacing:          spacing,
			HasSpacing:       visited["spacing"],
			DedupMaterials:   dedupMaterials,
			MergeByMaterial:  mergeByMaterial,
			Ground:           ground,
			Center:           center,
			DedupVerts:       dedupVerts,
			RecomputeNormals: recompute,
		}

		merge := func() (*scenemodel.Built, authormeshobservatory.MeshMergeReport, error) {
			if !keepParts {
				return authormeshobservatory.MergeBuiltMeshes(builts, opts)
			}
			inputs := make([]scenescatter.MergePartInput, len(builts))
			for i, b := range builts {
				inputs[i] = scenescatter.MergePartInput{Name: clicore.SceneBase(args[i]), Built: b}
			}
			return authormeshobservatory.MergeKeepingParts(inputs, opts)
		}
		merged, rep, err := merge()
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
		for i, in := range args {
			rep.Placements[i].Input = in
		}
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
