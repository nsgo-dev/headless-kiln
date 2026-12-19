package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var latticeCommand = &command{
	name:    "lattice",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Deform a model with a fitted u,v,w control-point lattice (Blender Lattice modifier)",
	define:  defineLattice,
}

type latticeResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshchair.LatticeDeformReport
}

func defineLattice(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultLatticeDeformOptions()
	var (
		out        string
		resStr     string
		interp     string
		preset     string
		axis       string
		strength   float64
		pointsStr  string
		pointsFile string
		group      string
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-lattice.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&resStr, "res", "2,2,2", "control points along x,y,z as `u,v,w`, each 1-64")
	fs.StringVar(&interp, "interp", defaults.Interp, "`interpolation` between control points: linear, cardinal, catmull-rom or bspline")
	fs.StringVar(&preset, "preset", defaults.Preset, "procedural control-point `displacement`: none, bulge, pinch, taper or twist")
	fs.StringVar(&axis, "axis", defaults.Axis, "preset long `axis`: x, y or z")
	fs.Float64Var(&strength, "strength", defaults.Strength, "preset `strength` in [-10, 10]; for twist, the far end's turn in half turns")
	fs.StringVar(&pointsStr, "points", "", "control point offsets in metres as `i,j,k:dx,dy,dz;...`, added to the preset")
	fs.StringVar(&pointsFile, "points-file", "", "JSON `file` with an array of {\"i\",\"j\",\"k\",\"offset\":[dx,dy,dz]} control point offsets")
	fs.StringVar(&group, "group", "", "deform only objects whose object or node name contains one of these comma-separated `substrings`; the lattice fits them alone")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("lattice takes one model or scene file, got %d arguments", len(args))
		}
		opts := authormeshchair.LatticeDeformOptions{Interp: interp, Preset: preset, Axis: axis, Strength: strength}
		var err error
		if opts.Res, err = authormeshchair.ParseLatticeRes(resStr); err != nil {
			return usagef("-res: %v", err)
		}
		if opts.Points, err = authormeshchair.ParseLatticePoints(pointsStr); err != nil {
			return usagef("-points: %v", err)
		}
		if pointsFile != "" {
			data, err := os.ReadFile(pointsFile)
			if err != nil {
				return usagef("-points-file: %v", err)
			}
			var filePoints []authormeshchair.LatticePointOffset
			if err := json.Unmarshal(data, &filePoints); err != nil {
				return usagef("-points-file %s: %v", pointsFile, err)
			}
			opts.Points = append(opts.Points, filePoints...)
		}
		if group != "" {
			opts.Groups = strings.Split(group, ",")
		}
		if err := authormeshchair.NormalizeLatticeDeformOptions(&opts); err != nil {
			return usagef("%v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-lattice.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := latticeResult{
			result: result{Version: jsonVersion, Command: "lattice"},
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

		rep, err := authormeshchair.LatticeDeformBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.LatticeDeformReport = rep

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
			fmt.Fprintf(a.stdout, "%s (lattice %dx%dx%d %s, %d points displaced, %d/%d verts moved, max %.4g m, %d bytes)\n",
				out, rep.Res[0], rep.Res[1], rep.Res[2], rep.Interp, rep.DisplacedPoints,
				rep.VerticesMoved, rep.VerticesProcessed, rep.MaxDisplacement, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
