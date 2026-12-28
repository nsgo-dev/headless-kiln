package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoredgemark"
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

var EdgemarkCommand = &cliassemble2.Command{
	Name:    "edgemark",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Mark edges picked by edge list, material or vertex group boundary, UV seam or angle range with crease, bevel weight and sharp marks in an <output>.edgemarks.json sidecar that subdiv, bevel and edgesplit read",
	Define:  defineEdgemark,
}

type EdgemarkResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authoredgemark.Report
}

func defineEdgemark(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		selectList  string
		crease      float64
		bevelWeight float64
		sharp       bool
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+", written with its edge marks sidecar (default out/<name>-marked.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&selectList, "select", "", "comma-separated edge `sources`: edges:<file> (vertex index or position pairs, as kiln uv -seams reads), material (where materials meet), vgroup:<name> (round a vertex group), seam (where UVs are already cut) and angle:<min>[-<max>] (dihedral degrees, 0 flat)")
	fs.Float64Var(&crease, "crease", 0, "subdivision crease `c` in [0, 1] to set on the selected edges: 1 stays sharp, 0.5 lands halfway")
	fs.Float64Var(&bevelWeight, "bevel-weight", 0, "bevel weight `w` in [0, 1] to set on the selected edges, read by kiln bevel -weights")
	fs.BoolVar(&sharp, "sharp", false, "mark the selected edges sharp, so kiln edgesplit splits their normals (-sharp=false clears it)")
	edgeMarks := climesh.DefineEdgeMarks(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("edgemark takes one model or scene file, got %d arguments", len(args))
		}
		var vals authoredgemark.Values
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "crease":
				vals.Crease = &crease
			case "bevel-weight":
				vals.BevelWeight = &bevelWeight
			case "sharp":
				vals.Sharp = &sharp
			}
		})
		if vals.Crease == nil && vals.BevelWeight == nil && vals.Sharp == nil {
			return clicore.Usagef("edgemark needs a mark to set: -crease, -bevel-weight or -sharp")
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"-crease", crease}, {"-bevel-weight", bevelWeight}} {
			if math.IsNaN(f.v) || f.v < 0 || f.v > 1 {
				return clicore.Usagef("%s must be in [0, 1], got %v", f.name, f.v)
			}
		}
		sel, err := authoredgemark.ParseSelection(selectList, os.ReadFile)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-marked.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		existing, _, err := climesh.LoadEdgeMarks(*edgeMarks, inPath)
		if err != nil {
			return err
		}

		doc := EdgemarkResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "edgemark"},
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

		rep, marks, err := authoredgemark.MarkBuilt(sc.Built, sel, vals, existing)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		doc.Report = rep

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
		p, err := climesh.WriteEdgeMarks(out, marks)
		if err != nil {
			return err
		}
		doc.Sidecars = append(doc.Sidecars, p)

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (selected %d edges; crease %d, bevel %d, sharp %d edges marked in %s, %d bytes)\n",
				out, rep.SelectedEdges, rep.CreaseEdges, rep.BevelEdges, rep.SharpEdges, p, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
