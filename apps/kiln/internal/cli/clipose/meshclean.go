package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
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

var MeshcleanCommand = &cliassemble2.Command{
	Name:    "meshclean",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Clean up a mesh for game export: weld by distance, drop degenerate/duplicate faces and loose vertices, fix inside-out shells, and strip unused materials; -all also welds across hard edges, fills holes, orients every face outward and computes face-weighted normals",
	Define:  defineMeshClean,
}

type MeshcleanResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.MeshCleanReport
	// Repair counts what -all, -fill-holes, -orient and -weighted-normals did after the other passes, over the parts.
	Repair *authormeshchair.SeamRepairReport `json:"repair,omitempty"`
}

func defineMeshClean(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out                  string
		weld                 float64
		uvEps                float64
		normalAngle          float64
		ignoreSeams          bool
		removeDegenerate     bool
		minArea              float64
		removeLoose          bool
		fixWinding           bool
		recalcNormals        bool
		stripUnusedMaterials bool
		dropEmpty            bool
		removeDuplicates     bool
		fixNormals           bool
		fixNaN               bool
		fixTangents          bool
		all                  bool
		fillHoles            bool
		maxHoleEdges         int
		orient               bool
		weightedNormals      bool
		hardAngle            float64
		weightModeStr        string
		weightPower          float64
		asJSON               bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-cleaned.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&all, "all", false, "repair everything in one pass: weld across hard edges (and UV seams with -ignore-seams, which leaves textured faces without UV area), drop degenerate and duplicate triangles and loose vertices, and turn on -fill-holes, -orient and -weighted-normals, any of which =false leaves out")
	fs.Float64Var(&weld, "weld-tol", authornormal.DefaultMeshCleanWeld, "spatial vertex weld distance in `metres` (0 disables)")
	fs.Float64Var(&uvEps, "uv-tol", authornormal.DefaultMeshCleanUVEps, "UV seam threshold for -weld-tol")
	fs.Float64Var(&normalAngle, "normal-angle", authornormal.DefaultMeshCleanNormalAngleDeg, "normal angle threshold in `degrees` (0-180) preserving hard edges during -weld-tol")
	fs.BoolVar(&ignoreSeams, "ignore-seams", false, "weld vertices within -weld-tol distance even across hard edges and UV seams")
	fs.BoolVar(&removeDegenerate, "remove-degenerate", true, "remove triangles without area or with corners at one place, and exact duplicate triangles unless -remove-duplicates=false; a closed surface stays closed, since a triangle without area is merged along its short edge or folded into its neighbour, and one that allows neither stays and is counted as degen-kept")
	fs.BoolVar(&removeDuplicates, "remove-duplicates", true, "remove exact duplicate triangles sharing an unordered vertex triple, such as the back face of a double-sided sheet (default: as -remove-degenerate)")
	fs.Float64Var(&minArea, "min-area", authornormal.DefaultMeshCleanMinArea, "minimum triangle area in `m^2` kept by -remove-degenerate")
	fs.BoolVar(&removeLoose, "remove-loose", true, "remove unreferenced loose vertices and compact vertex buffers")
	fs.BoolVar(&fixWinding, "fix-winding", true, "flip closed inside-out mesh shells (negative signed volume) and recompute their normals and tangents")
	fs.BoolVar(&recalcNormals, "recalc-normals", false, "recompute unit vertex normals and glTF tangents on all primitives")
	fs.BoolVar(&stripUnusedMaterials, "strip-unused-materials", true, "drop materials not referenced by any remaining primitive and compact material indices")
	fs.BoolVar(&dropEmpty, "drop-empty", true, "remove primitives with zero remaining triangles after cleanup")
	fs.BoolVar(&fixNormals, "fix-normals", false, "replace missing, NaN, Inf and near-zero normals with smooth face normals and normalize the rest")
	fs.BoolVar(&fixNaN, "fix-nan", false, "set NaN and Inf in positions, normals, tangents, UVs, colours and skin weights to 0 before the other passes")
	fs.BoolVar(&fixTangents, "fix-tangents", false, "make existing tangents unit length and perpendicular to their normals, with w -1 or +1")
	fs.BoolVar(&fillHoles, "fill-holes", false, "find open boundary edge loops of up to -max-hole-edges edges and cap them by ear clipping or a centroid fan; hard edges, UV seams, the borders between materials and the outline of a flat sheet are no holes; kiln cap fills with more control")
	fs.IntVar(&maxHoleEdges, "max-hole-edges", authormeshchair.DefaultSeamMaxHoleEdges, "largest boundary edge count `N` of a hole that -fill-holes fills")
	fs.BoolVar(&orient, "orient", false, "give the faces of each connected shell one winding, turn closed shells outward and recompute smooth normals, where -fix-winding only flips shells that are inside out as a whole")
	fs.BoolVar(&weightedNormals, "weighted-normals", false, "compute Blender-style face-weighted vertex normals, splitting edges sharper than -hard-angle")
	fs.Float64Var(&hardAngle, "hard-angle", authormeshchair.DefaultSeamHardAngleDeg, "angle in `degrees` (0-180) between faces above which -weighted-normals splits their edge")
	fs.StringVar(&weightModeStr, "weight-mode", string(authormeshchair.SeamWeightArea), "face weighting `mode` for -weighted-normals: area, angle or combined")
	fs.Float64Var(&weightPower, "weight-power", authormeshchair.DefaultSeamWeightPower, "exponent `f` (> 0) of the face weights of -weighted-normals; higher favours large flat faces")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshclean takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return clicore.Usagef("-weld-tol must be >= 0, got %v", weld)
		}
		if math.IsNaN(uvEps) || math.IsInf(uvEps, 0) || uvEps < 0 {
			return clicore.Usagef("-uv-tol must be >= 0, got %v", uvEps)
		}
		if math.IsNaN(normalAngle) || math.IsInf(normalAngle, 0) || normalAngle < 0 || normalAngle > 180 {
			return clicore.Usagef("-normal-angle must be in [0, 180], got %v", normalAngle)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return clicore.Usagef("-min-area must be >= 0, got %v", minArea)
		}

		if maxHoleEdges < 3 {
			return clicore.Usagef("-max-hole-edges must be at least 3, got %d", maxHoleEdges)
		}
		if math.IsNaN(hardAngle) || math.IsInf(hardAngle, 0) || hardAngle < 0 || hardAngle > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngle)
		}
		weightMode, err := authormeshchair.ParseSeamWeightMode(weightModeStr)
		if err != nil {
			return clicore.Usagef("-weight-mode: %v", err)
		}
		if math.IsNaN(weightPower) || math.IsInf(weightPower, 0) || weightPower <= 0 {
			return clicore.Usagef("-weight-power must be > 0, got %v", weightPower)
		}

		if !clicore.FlagSet(fs, "remove-duplicates") {
			removeDuplicates = removeDegenerate
		}
		if all {
			for _, name := range []string{"uv-tol", "normal-angle", "min-area", "remove-duplicates", "remove-loose", "fix-winding", "recalc-normals"} {
				if clicore.FlagSet(fs, name) {
					return clicore.Usagef("-%s cannot be combined with -all, which welds, cleans, winds and shades the mesh its own way; leave -all out and name the passes to choose them one by one", name)
				}
			}
			for name, on := range map[string]*bool{"fill-holes": &fillHoles, "orient": &orient, "weighted-normals": &weightedNormals} {
				*on = *on || !clicore.FlagSet(fs, name)
			}
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-cleaned.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := MeshcleanResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshclean"},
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

		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		opts := authornormal.MeshCleanOptions{
			Weld:                 weld,
			UVEps:                uvEps,
			NormalAngleDeg:       normalAngle,
			IgnoreSeams:          ignoreSeams,
			RemoveDegenerate:     removeDegenerate,
			MinArea:              minArea,
			RemoveLoose:          removeLoose,
			FixWinding:           fixWinding,
			RecalcNormals:        recalcNormals,
			StripUnusedMaterials: stripUnusedMaterials,
			DropEmpty:            dropEmpty,
			RemoveDuplicates:     removeDuplicates,
			FixNormals:           fixNormals,
			FixNaN:               fixNaN,
			FixTangents:          fixTangents,
		}

		repair := authormeshchair.SeamRepairOptions{
			FillHoles:       fillHoles,
			MaxHoleEdges:    maxHoleEdges,
			RecalcNormals:   orient,
			WeightedNormals: weightedNormals,
			HardAngleDeg:    hardAngle,
			WeightMode:      weightMode,
			WeightPower:     weightPower,
		}
		if all {
			// The repair welds and cleans itself, but would cut the triangles without area out of a closed surface, so those go before it.
			repair.Weld, repair.WeldEpsilon, repair.KeepUVSeams, repair.Clean = weld > 0, weld, !ignoreSeams, removeDegenerate
			repair.CleanAreaEps = math.SmallestNonzeroFloat64
			opts.WeldLater, opts.NormalAngleDeg, opts.Weld, opts.RemoveDuplicates, opts.RemoveLoose, opts.FixWinding = weld, 180, 0, false, false, false
		}

		var before authormeshchair.SeamMetrics
		if all {
			before = authorseamrepair.MeasureBuiltSeams(sc.Built)
		}
		rep, err := authornormal.CleanBuiltMesh(sc.Built, opts)
		if err != nil {
			return err
		}
		if all || fillHoles || orient || weightedNormals {
			r, err := authorseamrepair.RepairBuiltSeams(sc.Built, repair)
			if err != nil {
				return err
			}
			doc.Repair = &r
			doc.Diagnostics = append(doc.Diagnostics, openEdgesLeft(r, fillHoles || all, out)...)
			rep.VerticesAfter += r.After.Vertices - r.Before.Vertices
			rep.TrianglesAfter += r.After.Triangles - r.Before.Triangles
			rep.VerticesWelded += r.WeldedVertices
			rep.LooseVerticesRemoved += r.LooseVerticesRemoved
			rep.DegenerateRemoved += r.DegenerateRemoved
			rep.DuplicatesRemoved += r.DuplicateFacesRemoved
			if all {
				// The triangles without area that went ahead of the repair are part of it.
				r.Before, r.DegenerateRemoved = before, rep.DegenerateRemoved
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshclean")...)
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		if format == "glb" {
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
				return err
			}
		} else {
			var eds []diag.Diagnostic
			if outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem}); err != nil {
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
		doc.MeshCleanReport = rep

		if !asJSON {
			fixNote := ""
			if rep.DegenerateKept > 0 {
				fixNote = fmt.Sprintf(", degen-kept=%d", rep.DegenerateKept)
			}
			if fixNormals {
				fixNote += fmt.Sprintf(", normals-fixed=%d", rep.NormalsFixed)
			}
			if fixNaN {
				fixNote += fmt.Sprintf(", nans-fixed=%d", rep.NaNsFixed)
			}
			if fixTangents {
				fixNote += fmt.Sprintf(", tangents-fixed=%d", rep.TangentsFixed)
			}
			if r := doc.Repair; r != nil {
				fixNote += fmt.Sprintf(", boundary %d->%d, non-manifold %d->%d, holes=%d, flipped=%d, hard-edges=%d",
					r.Before.BoundaryEdges, r.After.BoundaryEdges, r.Before.NonManifoldEdges, r.After.NonManifoldEdges,
					r.HolesFilled, r.FlippedFaces, r.HardEdgesSplit)
			}
			fmt.Fprintf(a.Stdout,
				"%s (verts %d->%d welded=%d loose=%d, tris %d->%d degen=%d dups=%d, shells-flipped=%d, mats %d->%d, empty-prims=%d%s, %d bytes)\n",
				out,
				rep.VerticesBefore, rep.VerticesAfter, rep.VerticesWelded, rep.LooseVerticesRemoved,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.DegenerateRemoved, rep.DuplicatesRemoved,
				rep.ShellsFlipped,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.EmptyPrimitivesRemoved,
				fixNote,
				doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// openEdgesLeft says why a repair that fills holes, whose result goes to out, left edges open, and how to close them.
func openEdgesLeft(r authormeshchair.SeamRepairReport, fillHoles bool, out string) []diag.Diagnostic {
	if !fillHoles || r.After.BoundaryEdges == 0 {
		return nil
	}
	var why, fix []string
	if n := r.LargestSkipped; n > 0 {
		why = append(why, fmt.Sprintf("a hole of %d edges is larger than -max-hole-edges", n))
		fix = append(fix, fmt.Sprintf("-max-hole-edges %d", n))
	} else if n := r.HolesSkipped; n > 0 {
		why = append(why, fmt.Sprintf("%d cracks have no area to fill", n))
		fix = append(fix, "a larger -weld-tol")
	}
	if n := r.Sheets; n > 0 {
		why = append(why, fmt.Sprintf("%d open sheets or loose crumbs keep their outline", n))
		fix = append(fix, fmt.Sprintf("kiln split %s -min-tris 200 -o clean.glb, which drops crumbs", out))
	}
	if why == nil {
		return nil
	}
	return []diag.Diagnostic{{Severity: diag.Info, Stage: diag.StageMesh, Code: diag.CodeMeshcleanOpen, File: out,
		Message: fmt.Sprintf("%d edges are still open: %s", r.After.BoundaryEdges, strings.Join(why, ", and ")), Fix: strings.Join(fix, "; ")}}
}
