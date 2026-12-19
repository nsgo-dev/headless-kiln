package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var capCommand = &command{
	name:    "cap",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Fill open mesh holes and cap boundary edge loops into watertight solids (Blender Fill Holes)",
	define:  defineCap,
}

type capResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.HoleFillReport
}

func defineCap(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		mode           string
		maxEdges       int
		recalcTangents bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&mode, "mode", authorseamrepair.HoleFillModeEarClip, "cap triangulation mode: earclip (Newell-plane ear-clipping, handles concave loops) or fan (centroid triangle fan)")
	fs.IntVar(&maxEdges, "max-edges", 0, "fill only boundary loops with at most `N` edges (0 = unlimited)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", false, "regenerate glTF tangents on parts after capping")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-capped.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("cap takes one model or scene file, got %d arguments", len(args))
		}
		normMode := strings.ToLower(strings.TrimSpace(mode))
		if normMode != authorseamrepair.HoleFillModeEarClip && normMode != authorseamrepair.HoleFillModeFan {
			return usagef("-mode must be %q or %q, got %q", authorseamrepair.HoleFillModeEarClip, authorseamrepair.HoleFillModeFan, mode)
		}
		if maxEdges < 0 {
			return usagef("-max-edges must be >= 0, got %d", maxEdges)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-capped.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := capResult{
			result: result{Version: jsonVersion, Command: "cap"},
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

		rep, err := authorseamrepair.HoleFillBuilt(sc.Built, authorseamrepair.HoleFillOptions{
			Mode:           normMode,
			MaxEdges:       maxEdges,
			RecalcTangents: recalcTangents,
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
			fmt.Fprintf(a.stdout,
				"%s (mode %s, holes %d/%d filled, skipped %d, +%d tris, +%d verts, boundary-edges %d->%d, %d bytes)\n",
				out,
				rep.Mode,
				rep.HolesFilled, rep.HolesFound, rep.HolesSkipped,
				rep.TrianglesAdded, rep.VerticesAdded,
				rep.BoundaryEdgesBefore, rep.BoundaryEdgesAfter,
				doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
