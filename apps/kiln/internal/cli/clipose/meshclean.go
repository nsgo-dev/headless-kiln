package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MeshcleanCommand = &cliassemble2.Command{
	Name:    "meshclean",
	Args:    "<input.glb>",
	Summary: "Clean up a mesh for game export: weld by distance, drop degenerate/duplicate faces and loose vertices, fix inside-out shells, and strip unused materials",
	Define:  defineMeshClean,
}

type MeshcleanResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authornormal.MeshCleanReport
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
		asJSON               bool
	)
	fs.StringVar(&out, "o", "", "output GLB `file` (default out/<name>-cleaned.glb)")
	fs.Float64Var(&weld, "weld-tol", authornormal.DefaultMeshCleanWeld, "spatial vertex weld distance in `metres` (0 disables)")
	fs.Float64Var(&uvEps, "uv-eps", authornormal.DefaultMeshCleanUVEps, "UV seam threshold for -weld-tol")
	fs.Float64Var(&normalAngle, "normal-angle", authornormal.DefaultMeshCleanNormalAngleDeg, "normal angle threshold in `degrees` (0-180) preserving hard edges during -weld-tol")
	fs.BoolVar(&ignoreSeams, "ignore-seams", false, "weld vertices within -weld-tol distance even across hard edges and UV seams")
	fs.BoolVar(&removeDegenerate, "remove-degenerate", true, "remove repeated-index and near-zero-area triangles, and exact duplicate triangles unless -remove-duplicates=false")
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
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshclean takes one input model file, got %d arguments", len(args))
		}
		if math.IsNaN(weld) || math.IsInf(weld, 0) || weld < 0 {
			return clicore.Usagef("-weld-tol must be >= 0, got %v", weld)
		}
		if math.IsNaN(uvEps) || math.IsInf(uvEps, 0) || uvEps < 0 {
			return clicore.Usagef("-uv-eps must be >= 0, got %v", uvEps)
		}
		if math.IsNaN(normalAngle) || math.IsInf(normalAngle, 0) || normalAngle < 0 || normalAngle > 180 {
			return clicore.Usagef("-normal-angle must be in [0, 180], got %v", normalAngle)
		}
		if math.IsNaN(minArea) || math.IsInf(minArea, 0) || minArea < 0 {
			return clicore.Usagef("-min-area must be >= 0, got %v", minArea)
		}

		if !clicore.FlagSet(fs, "remove-duplicates") {
			removeDuplicates = removeDegenerate
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-cleaned.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := MeshcleanResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshclean"},
			Input:      inPath,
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

		rep, err := authornormal.CleanBuiltMesh(sc.Built, opts)
		if err != nil {
			return err
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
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
		doc.MeshCleanReport = rep

		if !asJSON {
			fixNote := ""
			if fixNormals {
				fixNote = fmt.Sprintf(", normals-fixed=%d", rep.NormalsFixed)
			}
			if fixNaN {
				fixNote += fmt.Sprintf(", nans-fixed=%d", rep.NaNsFixed)
			}
			if fixTangents {
				fixNote += fmt.Sprintf(", tangents-fixed=%d", rep.TangentsFixed)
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
