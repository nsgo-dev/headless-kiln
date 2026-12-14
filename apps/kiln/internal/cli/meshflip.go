package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshflipCommand = &command{
	name:    "meshflip",
	args:    "<input.glb>",
	summary: "Flip triangle winding, auto-orient connected shells outward or inward, and optionally recompute crease-aware vertex normals",
	define:  mflpDefine,
}

type mflpResult struct {
	result
	author.MeshFlipReport
}

func mflpDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		mode             string
		weldTol          float64
		recomputeNormals bool
		creaseDeg        float64
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&mode, "mode", string(author.MeshFlipModeOutward), "orientation `mode`: outward, inward or flip")
	fs.Float64Var(&weldTol, "weld-tol", author.DefaultMeshFlipWeldTol, "spatial weld tolerance in `metres` for connected-shell adjacency (> 0)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "recalculate angle-weighted smooth/creased vertex normals after winding orientation")
	fs.Float64Var(&creaseDeg, "crease-deg", author.DefaultMeshFlipCreaseDeg, "crease angle threshold in `degrees` [0..180] for normal recomputation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshflip takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshflip needs -o <output.glb>")
		}
		parsedMode, err := author.ParseMeshFlipMode(mode)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return usagef("-weld-tol must be > 0, got %v", weldTol)
		}
		if math.IsNaN(creaseDeg) || math.IsInf(creaseDeg, 0) || creaseDeg < 0 || creaseDeg > 180 {
			return usagef("-crease-deg must be in [0, 180], got %v", creaseDeg)
		}

		opts := author.DefaultMeshFlipOptions()
		opts.Mode = parsedMode
		opts.WeldTol = weldTol
		opts.RecomputeNormals = recomputeNormals
		opts.CreaseDeg = creaseDeg
		opts.CreaseDegSet = true

		rep, err := author.FlipMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mflpResult{
			result:         result{Version: jsonVersion, Command: "meshflip"},
			MeshFlipReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (mode=%s, shells=%d flipped=%d, tris=%d flipped=%d, vol=%.4g -> %.4g, recomputeNormals=%t)\n",
				rep.Output, rep.Mode, rep.TotalShells, rep.ShellsFlipped,
				rep.TotalTriangles, rep.TrianglesFlipped,
				rep.SignedVolumeBefore, rep.SignedVolumeAfter, rep.RecomputeNormals)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
