package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var capCommand = &cliassemble2.Command{
	Name:    "cap",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Fill open mesh holes and cap boundary edge loops into watertight solids (Blender Fill Holes); the borders between materials and the seams of UVs and hard edges are no holes",
	Define:  defineCap,
}

type CapResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.HoleFillReport
}

func defineCap(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		mode           string
		maxEdges       int
		recalcTangents bool
		flip           bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&mode, "mode", authorseamrepair.HoleFillModeEarClip, "cap triangulation mode: earclip (Newell-plane ear-clipping, handles concave loops) or fan (centroid triangle fan)")
	fs.IntVar(&maxEdges, "max-edges", 0, "fill only boundary loops with at most `N` edges (0 = unlimited)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", false, "regenerate glTF tangents on parts after capping")
	fs.BoolVar(&flip, "flip", false, "wind the caps the other way, facing into the mesh, with their normals reversed")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-capped.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("cap takes one model or scene file, got %d arguments", len(args))
		}
		normMode := strings.ToLower(strings.TrimSpace(mode))
		if normMode != authorseamrepair.HoleFillModeEarClip && normMode != authorseamrepair.HoleFillModeFan {
			return clicore.Usagef("-mode must be %q or %q, got %q", authorseamrepair.HoleFillModeEarClip, authorseamrepair.HoleFillModeFan, mode)
		}
		if maxEdges < 0 {
			return clicore.Usagef("-max-edges must be >= 0, got %d", maxEdges)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-capped.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := CapResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cap"},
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

		rep, err := authorseamrepair.HoleFillBuilt(sc.Built, authorseamrepair.HoleFillOptions{
			Mode:           normMode,
			MaxEdges:       maxEdges,
			RecalcTangents: recalcTangents,
			Flip:           flip,
		})
		if err != nil {
			return err
		}
		doc.HoleFillReport = rep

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
			fmt.Fprintf(a.Stdout,
				"%s (mode %s, holes %d/%d filled, skipped %d, +%d tris, +%d verts, boundary-edges %d->%d, %d bytes)\n",
				out,
				rep.Mode,
				rep.HolesFilled, rep.HolesFound, rep.HolesSkipped,
				rep.TrianglesAdded, rep.VerticesAdded,
				rep.BoundaryEdgesBefore, rep.BoundaryEdgesAfter,
				doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
