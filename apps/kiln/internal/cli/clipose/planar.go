package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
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

var PlanarCommand = &cliassemble2.Command{
	Name:    "planar",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Dissolve coplanar interior edges and collinear boundary vertices (Blender Planar Decimate)",
	Define:  definePlanar,
}

type PlanarResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.PlanarDecimateReport
}

func definePlanar(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out               string
		angleDeg          float64
		collinearAngleDeg float64
		delimitUV         bool
		recalcNormals     bool
		asJSON            bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-planar.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&angleDeg, "angle", authormeshdecimate.DefaultPlanarAngleDeg, "maximum dihedral angle in `degrees` (0-180) between coplanar triangles")
	fs.Float64Var(&collinearAngleDeg, "collinear-angle", authormeshdecimate.DefaultPlanarCollinearAngleDeg, "maximum boundary turning angle in `degrees` (0-180) for dissolving collinear boundary vertices")
	fs.BoolVar(&delimitUV, "delimit-uv", true, "preserve UV seams and non-linear UV boundaries across planar regions")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute area-weighted vertex normals after planar decimation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("planar takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return clicore.Usagef("-angle must be in [0, 180], got %v", angleDeg)
		}
		if math.IsNaN(collinearAngleDeg) || math.IsInf(collinearAngleDeg, 0) || collinearAngleDeg < 0 || collinearAngleDeg > 180 {
			return clicore.Usagef("-collinear-angle must be in [0, 180], got %v", collinearAngleDeg)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-planar.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := PlanarResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "planar"},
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

		rep, err := authormeshdecimate.PlanarDecimateBuilt(sc.Built, authormeshdecimate.PlanarDecimateOptions{
			AngleDeg:          angleDeg,
			CollinearAngleDeg: collinearAngleDeg,
			DelimitUV:         delimitUV,
			RecalcNormals:     recalcNormals,
		})
		if err != nil {
			return err
		}
		doc.PlanarDecimateReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "planar")...)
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
				"%s (verts %d->%d, tris %d->%d, reduction %.1f%%, regions %d simplified / %d total, %d bytes)\n",
				out,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.ReductionPct,
				rep.RegionsSimplified, rep.PlanarRegions, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
