package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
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

var SolidifyCommand = &cliassemble2.Command{
	Name:    "solidify",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Thicken open or thin surface meshes into watertight 3D shells (Blender Solidify modifier)",
	Define:  defineSolidify,
}

type SolidifyResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorsolidify.SolidifyReport
}

func defineSolidify(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		thickness   float64
		offset      float64
		even        bool
		rim         bool
		onlyRim     bool
		flipNormals bool
		mode        string
		out         string
		asJSON      bool
	)
	fs.Float64Var(&thickness, "thickness", authorsolidify.DefaultSolidifyThickness, "shell wall thickness in `metres` (must be > 0)")
	fs.Float64Var(&offset, "offset", authorsolidify.DefaultSolidifyOffset, "shell placement bias `f` in [-1, 1] (-1 extrudes inward, 0 centers equally, +1 extrudes outward)")
	fs.BoolVar(&even, "even", true, "Blender Even Thickness mode: scale corner displacement by 1/max(cos(theta), 0.25) to preserve uniform wall thickness")
	fs.BoolVar(&rim, "rim", true, "stitch open boundary half-edges between the outer and inner shells with UV-mapped rim quads")
	fs.BoolVar(&onlyRim, "only-rim", false, "emit only the boundary rim strip (omits outer and inner shells)")
	fs.BoolVar(&flipNormals, "flip-normals", false, "invert output triangle winding and recomputed outward normals")
	fs.StringVar(&mode, "mode", "simple", "Blender Solidify `mode`: simple offsets each vertex along its averaged normal; complex splits vertices where three or more faces meet, solving each wedge's offset planes so every face keeps the thickness and the shell stays closed (implies -even)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-solidify.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("solidify takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clicore.Usagef("-thickness must be > 0, got %v", thickness)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -1 || offset > 1 {
			return clicore.Usagef("-offset must be in [-1, 1], got %v", offset)
		}
		if mode != "simple" && mode != "complex" {
			return clicore.Usagef("-mode must be simple or complex, got %q", mode)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-solidify.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := SolidifyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "solidify"},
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

		rep, err := authorsolidify.SolidifyBuilt(sc.Built, authorsolidify.SolidifyOptions{
			Thickness:   thickness,
			Offset:      offset,
			Even:        even,
			Rim:         rim,
			OnlyRim:     onlyRim,
			FlipNormals: flipNormals,
			Complex:     mode == "complex",
		})
		if err != nil {
			return err
		}
		doc.SolidifyReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "solidify")...)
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
				"%s (verts %d->%d, tris %d->%d, boundary-edges %d, rim-quads %d, thickness %.4g m, offset %.4g, %d bytes)\n",
				out,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.BoundaryEdges, rep.RimQuads,
				rep.Thickness, rep.Offset, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
