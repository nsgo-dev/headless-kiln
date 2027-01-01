package clitintmask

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

var QuadifyCommand = &cliassemble2.Command{
	Name:    "quadify",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Join adjacent triangles into quads, best-shaped first (Blender Tris to Quads)",
	Define:  defineQuadify,
}

type QuadifyResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.QuadifyReport
}

func defineQuadify(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := authormeshdecimate.DefaultQuadifyOptions()
	var (
		out    string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-quadify.obj); .obj writes quad faces, other formats keep the paired triangles next to each other")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&opts.FaceAngleDeg, "face-angle", opts.FaceAngleDeg, "maximum angle in `degrees` (0-180) between the normals of two triangles that join; 180 disables the check")
	fs.Float64Var(&opts.ShapeAngleDeg, "shape-angle", opts.ShapeAngleDeg, "maximum deviation in `degrees` (0-180) of each quad corner from a right angle; 180 disables the check")
	fs.BoolVar(&opts.CompareUVs, "uvs", false, "do not join across edges whose UVs differ")
	fs.BoolVar(&opts.CompareVColors, "vcols", false, "do not join across edges whose vertex colours differ")
	fs.BoolVar(&opts.CompareSeams, "seams", false, "do not join across seams: edges whose vertices are split, or that cross parts")
	fs.BoolVar(&opts.CompareSharp, "sharp", false, "do not join across sharp edges, where the vertex normals differ")
	fs.BoolVar(&opts.CompareMaterials, "materials", false, "do not join triangles with different materials")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("quadify takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(opts.FaceAngleDeg) || opts.FaceAngleDeg < 0 || opts.FaceAngleDeg > 180 {
			return clicore.Usagef("-face-angle must be in [0, 180], got %v", opts.FaceAngleDeg)
		}
		if math.IsNaN(opts.ShapeAngleDeg) || opts.ShapeAngleDeg < 0 || opts.ShapeAngleDeg > 180 {
			return clicore.Usagef("-shape-angle must be in [0, 180], got %v", opts.ShapeAngleDeg)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-quadify.obj")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := QuadifyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "quadify"},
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

		rep, err := authormeshdecimate.QuadifyBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.QuadifyReport = rep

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
			kept := ""
			if rep.Kept > 0 {
				kept = fmt.Sprintf(", kept %d quads and n-gons it had", rep.Kept)
			}
			fmt.Fprintf(a.Stdout, "%s (tris %d -> quads %d + tris %d%s, %d bytes)\n",
				out, rep.TrianglesIn, rep.Quads, rep.TrianglesLeft, kept, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
