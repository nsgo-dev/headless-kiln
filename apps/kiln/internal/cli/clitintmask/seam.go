package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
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

var SeamCommand = &cliassemble2.Command{
	Name:    "seam",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Weld close seams, clean degenerates/duplicates, fill boundary holes, recalculate outward winding and compute Blender-style face-weighted normals",
	Define:  defineSeam,
}

type SeamResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshchair.SeamRepairReport
}

func defineSeam(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		all             bool
		weldEps         float64
		ignoreSeams     bool
		clean           bool
		fillHoles       bool
		maxHoleEdges    int
		recalcNormals   bool
		weightedNormals bool
		hardAngleDeg    float64
		weightModeStr   string
		weightPower     float64
		asJSON          bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-repaired.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&all, "all", false, "run full game-mesh cleanup: weld, clean, fill-holes, fix-winding and weighted-normals")
	fs.Float64Var(&weldEps, "weld-tol", -1, "weld vertices within `metres` using spatial hashing (0 welds exact duplicates; negative disables unless -all is set)")
	fs.BoolVar(&ignoreSeams, "ignore-seams", true, "with -weld-tol, merge vertices across UV seams; false merges only vertices whose UVs also match")
	fs.BoolVar(&clean, "clean", false, "remove zero-area/sliver triangles, duplicate faces and unreferenced loose vertices")
	fs.BoolVar(&fillHoles, "fill-holes", false, "detect open boundary edge loops up to -max-hole-edges and cap them via ear-clipping or centroid fan")
	fs.IntVar(&maxHoleEdges, "max-hole-edges", authormeshchair.DefaultSeamMaxHoleEdges, "maximum boundary edge count `N` for a hole loop to be filled by -fill-holes")
	fs.BoolVar(&recalcNormals, "fix-winding", false, "propagate consistent winding per connected shell, flip closed shells to point strictly outward and recompute smooth normals (left to -weighted-normals when it is set)")
	fs.BoolVar(&weightedNormals, "weighted-normals", false, "compute Blender-style face-weighted vertex normals with sharp-edge splitting above -hard-angle")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authormeshchair.DefaultSeamHardAngleDeg, "dihedral angle threshold in `degrees` (0-180) above which -weighted-normals splits sharp edges")
	fs.StringVar(&weightModeStr, "weight-mode", string(authormeshchair.SeamWeightArea), "face weighting `mode` for -weighted-normals: area, angle or combined")
	fs.Float64Var(&weightPower, "weight-power", authormeshchair.DefaultSeamWeightPower, "exponent `f` (> 0) applied to face weights for -weighted-normals; higher values favor large flat faces")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("seam takes one model or scene file, got %d arguments", len(args))
		}
		weldFlagSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "weld-tol" {
				weldFlagSet = true
			}
		})
		if weldFlagSet && (math.IsNaN(weldEps) || math.IsInf(weldEps, 0) || weldEps < 0) {
			return clicore.Usagef("-weld-tol must be non-negative, got %v", weldEps)
		}
		if maxHoleEdges < 3 {
			return clicore.Usagef("-max-hole-edges must be at least 3, got %d", maxHoleEdges)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}
		weightMode, err := authormeshchair.ParseSeamWeightMode(weightModeStr)
		if err != nil {
			return clicore.Usagef("-weight-mode: %v", err)
		}
		if math.IsNaN(weightPower) || math.IsInf(weightPower, 0) || weightPower <= 0 {
			return clicore.Usagef("-weight-power must be > 0, got %v", weightPower)
		}

		doWeld := weldFlagSet || all
		effectiveWeldEps := weldEps
		if doWeld && !weldFlagSet {
			effectiveWeldEps = authormeshchair.DefaultSeamWeldEpsilon
		}
		doClean := clean || all
		doFillHoles := fillHoles || all
		doRecalcNormals := recalcNormals || all
		doWeightedNormals := weightedNormals || all

		if !doWeld && !doClean && !doFillHoles && !doRecalcNormals && !doWeightedNormals {
			return clicore.Usagef("seam needs -all or at least one operation (-weld-tol, -clean, -fill-holes, -fix-winding, -weighted-normals)")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-repaired.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := SeamResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "seam"},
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

		rep, err := authorseamrepair.RepairBuiltSeams(sc.Built, authormeshchair.SeamRepairOptions{
			Weld:            doWeld,
			WeldEpsilon:     effectiveWeldEps,
			KeepUVSeams:     !ignoreSeams,
			Clean:           doClean,
			FillHoles:       doFillHoles,
			MaxHoleEdges:    maxHoleEdges,
			RecalcNormals:   doRecalcNormals,
			WeightedNormals: doWeightedNormals,
			HardAngleDeg:    hardAngleDeg,
			WeightMode:      weightMode,
			WeightPower:     weightPower,
		})
		if err != nil {
			return err
		}
		doc.SeamRepairReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "seam")...)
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
				"%s (verts %d->%d, tris %d->%d, boundary %d->%d, non-manifold %d->%d, welded %d, degen %d, dup %d, holes %d, flipped %d, hard-edges %d, %d bytes)\n",
				out,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles,
				rep.Before.BoundaryEdges, rep.After.BoundaryEdges,
				rep.Before.NonManifoldEdges, rep.After.NonManifoldEdges,
				rep.WeldedVertices, rep.DegenerateRemoved, rep.DuplicateFacesRemoved,
				rep.HolesFilled, rep.FlippedFaces, rep.HardEdgesSplit, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
