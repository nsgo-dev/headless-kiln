package meshde

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsubdivCommand = &clikit.Command{
	Name:    "meshsubdiv",
	Args:    "<input.glb>",
	Summary: "Subdivide GLB meshes with Loop smooth or Simple 1-to-4 refinement (Blender Subdivision Surface modifier)",
	Define:  msbdModDefine,
}

type msbdModResult struct {
	clikit.Result
	authormeshdecimate.MeshSubdivReport
}

func msbdModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshSubdivOptions()
	var (
		modeStr          string
		levels           int
		pinBoundaries    bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&modeStr, "mode", defaults.Mode, "subdivision `mode`: loop or simple")
	fs.IntVar(&levels, "levels", defaults.Levels, "subdivision `levels` in [1..4] (each level multiplies triangle count by 4)")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", defaults.PinBoundaries, "lock open boundary vertex positions in loop mode so borders stay flush")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth welded vertex normals after subdivision")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshsubdiv takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshsubdiv needs -o <output.glb>")
		}

		mode, err := authormeshdecimate.ParseMeshSubdivMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if levels < 1 || levels > 4 {
			return clikit.Usagef("-levels must be in [1..4], got %d", levels)
		}

		opts := authormeshdecimate.MeshSubdivOptions{
			Mode:             mode,
			Levels:           levels,
			PinBoundaries:    pinBoundaries,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshdecimate.SubdivMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := msbdModResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshsubdiv"},
			MeshSubdivReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, mode=%s, levels=%d, verts=%d->%d, tris=%d->%d)\n",
				rep.Output, rep.PrimitivesProcessed, rep.Mode, rep.Levels,
				rep.VerticesBefore, rep.VerticesAfter, rep.TrianglesBefore, rep.TrianglesAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
