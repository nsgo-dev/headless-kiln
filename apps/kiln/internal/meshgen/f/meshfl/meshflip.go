package meshfl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshflipCommand = &clikit.Command{
	Name:    "meshflip",
	Args:    "<input.glb>",
	Summary: "Flip triangle winding, auto-orient connected shells outward or inward, and optionally recompute crease-aware vertex normals",
	Define:  mflpDefine,
}

type mflpResult struct {
	clikit.Result
	authormeshglobe.MeshFlipReport
}

func mflpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode             string
		weldTol          float64
		recomputeNormals bool
		creaseDeg        float64
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&mode, "mode", string(authormeshglobe.MeshFlipModeOutward), "orientation `mode`: outward, inward or flip")
	fs.Float64Var(&weldTol, "weld-tol", authormeshglobe.DefaultMeshFlipWeldTol, "spatial weld tolerance in `metres` for connected-shell adjacency (> 0)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", false, "recalculate angle-weighted smooth/creased vertex normals after winding orientation")
	fs.Float64Var(&creaseDeg, "crease-deg", authormeshglobe.DefaultMeshFlipCreaseDeg, "crease angle threshold in `degrees` [0..180] for normal recomputation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshflip takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshflip needs -o <output.glb>")
		}
		parsedMode, err := authormeshglobe.ParseMeshFlipMode(mode)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if math.IsNaN(weldTol) || math.IsInf(weldTol, 0) || weldTol <= 0 {
			return clikit.Usagef("-weld-tol must be > 0, got %v", weldTol)
		}
		if math.IsNaN(creaseDeg) || math.IsInf(creaseDeg, 0) || creaseDeg < 0 || creaseDeg > 180 {
			return clikit.Usagef("-crease-deg must be in [0, 180], got %v", creaseDeg)
		}

		opts := authormeshglobe.DefaultMeshFlipOptions()
		opts.Mode = parsedMode
		opts.WeldTol = weldTol
		opts.RecomputeNormals = recomputeNormals
		opts.CreaseDeg = creaseDeg
		opts.CreaseDegSet = true

		rep, err := authormeshglobe.FlipMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mflpResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshflip"},
			MeshFlipReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, shells=%d flipped=%d, tris=%d flipped=%d, vol=%.4g -> %.4g, recomputeNormals=%t)\n",
				rep.Output, rep.Mode, rep.TotalShells, rep.ShellsFlipped,
				rep.TotalTriangles, rep.TrianglesFlipped,
				rep.SignedVolumeBefore, rep.SignedVolumeAfter, rep.RecomputeNormals)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
