package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var beautifyCommand = &command{
	name:    "beautify",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Flip the diagonals of nearly flat triangle pairs to raise their minimum angle, keeping vertices, seams and triangle count (Blender Beautify Faces)",
	define:  defineBeautify,
}

type beautifyResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.BeautifyReport
}

func defineBeautify(a *app, fs *flag.FlagSet) func(args []string) error {
	opts := authormeshdecimate.DefaultBeautifyOptions()
	var (
		shortest bool
		out      string
		asJSON   bool
	)
	fs.Float64Var(&opts.AngleDeg, "angle", opts.AngleDeg, "largest angle in `degrees` (0-180) between the two triangles of a pair, before and after the flip, that may flip")
	fs.BoolVar(&shortest, "shortest-diagonal", false, "prefer the shorter diagonal instead of the larger minimum angle (Blender Rotate Edge, Shortest Diagonal)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-beautify.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("beautify takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(opts.AngleDeg) || opts.AngleDeg < 0 || opts.AngleDeg > 180 {
			return usagef("-angle must be in [0, 180], got %v", opts.AngleDeg)
		}
		if shortest {
			opts.Method = authormeshdecimate.BeautifyShortest
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-beautify.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := beautifyResult{
			result: result{Version: jsonVersion, Command: "beautify"},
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

		rep, err := authormeshdecimate.BeautifyBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.BeautifyReport = rep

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
			fmt.Fprintf(a.stdout, "%s (%s angle=%.1fdeg flipped=%d/%d min angle %.2f -> %.2fdeg, tris=%d, %d bytes)\n",
				out, rep.Method, rep.AngleDeg, rep.Flipped, rep.InteriorEdges, rep.MinAngleBeforeDeg, rep.MinAngleAfterDeg, rep.Triangles, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
