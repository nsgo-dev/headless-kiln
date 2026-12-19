package meshcu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcutCommand = &clikit.Command{
	Name:    "meshcut",
	Args:    "<input.glb>",
	Summary: "Slice a mesh along an exact plane with optional destructible gap separation and planar-UV cross-section caps",
	Define:  mcutDefine,
}

type mcutResult struct {
	clikit.Result
	authormeshdam.MeshCutReport
}

func mcutDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		axis     string
		normal   string
		offset   float64
		relative bool
		keep     string
		gap      float64
		capCut   bool
		outPath  string
		asJSON   bool
	)

	fs.StringVar(&axis, "axis", authormeshdam.DefaultMeshCutAxis, "cutting plane `axis`: x, y or z (ignored when -normal is set)")
	fs.StringVar(&normal, "normal", "", "custom cutting plane normal as `nx,ny,nz` (overrides -axis)")
	fs.Float64Var(&offset, "offset", authormeshdam.DefaultMeshCutOffset, "plane `offset`: normalized [0..1] along bounds when -relative is true, or world-space distance in metres when -relative=false")
	fs.BoolVar(&relative, "relative", true, "interpret -offset as a normalized fraction [0..1] along mesh bounds")
	fs.StringVar(&keep, "keep", string(authormeshdam.MeshCutKeepBoth), "side(s) to keep: `mode` is pos, neg or both")
	fs.Float64Var(&gap, "gap", authormeshdam.DefaultMeshCutGap, "separation gap in `metres` between pos and neg halves when -keep=both (>= 0)")
	fs.BoolVar(&capCut, "cap", true, "close cross-section boundary loops on the cut plane with planar-UV cap faces")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshcut takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshcut needs -o <output.glb>")
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clikit.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return clikit.Usagef("-gap must be >= 0, got %v", gap)
		}
		parsedKeep, err := authormeshdam.ParseMeshCutKeep(keep)
		if err != nil {
			return clikit.Usagef("-keep: %v", err)
		}

		opts := authormeshdam.DefaultMeshCutOptions()
		opts.Offset = offset
		opts.Relative = relative
		opts.Keep = parsedKeep
		opts.Gap = gap
		opts.Cap = capCut

		normal = strings.TrimSpace(normal)
		if normal != "" {
			n, err := authormeshdam.ParseMeshCutNormal(normal)
			if err != nil {
				return clikit.Usagef("-normal: %v", err)
			}
			opts.Normal = n
			opts.HasNormal = true
		} else {
			ax := strings.ToLower(strings.TrimSpace(axis))
			if ax != "x" && ax != "y" && ax != "z" {
				return clikit.Usagef("-axis %q must be x, y or z", axis)
			}
			opts.Axis = ax
		}

		rep, err := authormeshdam.CutMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mcutResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshcut"},
			MeshCutReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d -> %d verts, %d -> %d tris, split=%d, cutEdges=%d, capTris=%d, keep=%s, gap=%.4g m)\n",
				rep.Output, rep.InputVertices, rep.OutputVertices, rep.InputTriangles, rep.OutputTriangles,
				rep.TrianglesSplit, rep.CutEdges, rep.CapTriangles, rep.Keep, rep.Gap)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
