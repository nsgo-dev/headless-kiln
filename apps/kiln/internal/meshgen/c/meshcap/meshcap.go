package meshcap

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcapCommand = &clikit.Command{
	Name:    "meshcap",
	Args:    "<input.glb>",
	Summary: "Detect and cap open boundary edge loops on GLB meshes to make them watertight (Blender Fill Holes)",
	Define:  mcapDefine,
}

type mcapResult struct {
	clikit.Result
	authormeshcatapult.MeshCapReport
}

func mcapDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCapOptions()
	var (
		maxSides int
		method   string
		flip     bool
		outPath  string
		asJSON   bool
	)

	fs.IntVar(&maxSides, "max-sides", defaults.MaxSides, "maximum boundary loop edge count to fill (0 fills all closed loops)")
	fs.StringVar(&method, "method", defaults.Method, "cap triangulation `method` (fan or earclip)")
	fs.BoolVar(&flip, "flip", defaults.Flip, "reverse cap face winding and normals")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshcap takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshcap needs -o <output.glb>")
		}
		if maxSides < 0 {
			return clikit.Usagef("-max-sides must be >= 0, got %d", maxSides)
		}
		m := strings.ToLower(strings.TrimSpace(method))
		if m != "fan" && m != "earclip" {
			return clikit.Usagef("-method must be fan or earclip, got %q", method)
		}

		opts := authormeshcatapult.MeshCapOptions{
			MaxSides: maxSides,
			Method:   m,
			Flip:     flip,
		}

		rep, err := authormeshcatapult.CapMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcapResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshcap"},
			MeshCapReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d/%d loops capped, %d->%d tris, +%d cap tris, open edges %d->%d, method=%s)\n",
				rep.Output, rep.PrimitivesProcessed, rep.LoopsCapped, rep.LoopsFound,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.CapTrianglesAdded,
				rep.OpenEdgesBefore, rep.OpenEdgesAfter, rep.Method)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
