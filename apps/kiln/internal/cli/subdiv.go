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

var subdivCommand = &command{
	name:    "subdiv",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Subdivide meshes with Loop, Catmull-Clark or Simple subdivision, crease-angle preservation and optional Taubin volume-preserving smoothing",
	define:  defineSubdiv,
}

type subdivResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.SubdivReport
}

func defineSubdiv(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out         string
		schemeStr   string
		levels      int
		creaseAngle float64
		smoothIters int
		asJSON      bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-subdiv.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&schemeStr, "scheme", string(authormeshdecimate.SubdivLoop), "subdivision `scheme`: loop (smooth triangles with crease rules), catmull (quad reconstruction + Catmull-Clark) or simple (exact 1-to-4 midpoint split)")
	fs.IntVar(&levels, "levels", authormeshdecimate.DefaultSubdivLevels, fmt.Sprintf("subdivision `levels` (1-%d)", authormeshdecimate.MaxSubdivLevels))
	fs.Float64Var(&creaseAngle, "crease-angle", authormeshdecimate.DefaultSubdivCreaseAngleDeg, "dihedral angle threshold in `degrees` (0-180) above which edges are marked as sharp creases; 180 smooths all edges")
	fs.IntVar(&smoothIters, "smooth", 0, "optional post-subdivision Taubin volume-preserving smoothing `iterations` (>= 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("subdiv takes one model or scene file, got %d arguments", len(args))
		}
		scheme, err := authormeshdecimate.ParseSubdivScheme(schemeStr)
		if err != nil {
			return usagef("-scheme: %v", err)
		}
		if levels < 1 || levels > authormeshdecimate.MaxSubdivLevels {
			return usagef("-levels must be between 1 and %d, got %d", authormeshdecimate.MaxSubdivLevels, levels)
		}
		if math.IsNaN(creaseAngle) || math.IsInf(creaseAngle, 0) || creaseAngle < 0 || creaseAngle > 180 {
			return usagef("-crease-angle must be in [0, 180], got %v", creaseAngle)
		}
		if smoothIters < 0 {
			return usagef("-smooth must be >= 0, got %d", smoothIters)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-subdiv.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := subdivResult{
			result: result{Version: jsonVersion, Command: "subdiv"},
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

		rep, err := authormeshdecimate.SubdivBuilt(sc.Built, authormeshdecimate.SubdivOptions{
			Scheme:           scheme,
			Levels:           levels,
			CreaseAngleDeg:   creaseAngle,
			SmoothIterations: smoothIters,
		})
		if err != nil {
			return err
		}
		doc.SubdivReport = rep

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
				"%s (scheme=%s, levels=%d, creases=%d, smooth=%d, verts %d->%d, tris %d->%d, %d bytes)\n",
				out, rep.Scheme, rep.Levels, rep.CreaseEdgeCount, rep.SmoothIterations,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
