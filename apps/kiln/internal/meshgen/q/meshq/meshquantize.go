package meshq

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshquantizeCommand = &clikit.Command{
	Name:    "meshquantize",
	Args:    "<input.glb>",
	Summary: "Quantize GLB vertex positions and UVs to fixed-point bit depths or a world grid",
	Define:  mqntDefine,
}

type mqntResult struct {
	clikit.Result
	authormeshrocket.MeshQuantizeReport
}

func mqntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshQuantizeOptions()
	var (
		posBits          int
		gridStep         float64
		uvBits           int
		dropDegenerate   bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.IntVar(&posBits, "pos-bits", defaults.PosBits, "fixed-point position bit `depth` in [0, 16] across the mesh bounds (0 disables)")
	fs.Float64Var(&gridStep, "grid", defaults.GridStep, "explicit world-space grid `step` (> 0 overrides -pos-bits)")
	fs.IntVar(&uvBits, "uv-bits", defaults.UVBits, "UV quantization bit `depth` in [0, 16] (0 disables)")
	fs.BoolVar(&dropDegenerate, "drop-degenerate", defaults.DropDegenerate, "remove triangles collapsed to zero area after quantization")
	fs.BoolVar(&recomputeNormals, "recalc-normals", defaults.RecomputeNormals, "recompute vertex normals after quantization")
	fs.StringVar(&outPath, "o", "", "output .glb `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshquantize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshquantize needs -o <output.glb>")
		}
		if err := clikit.NeedGLB(outPath, "only a .glb holds quantized vertices"); err != nil {
			return err
		}
		if posBits < 0 || posBits > 16 {
			return clikit.Usagef("-pos-bits must be in [0, 16], got %d", posBits)
		}
		if math.IsNaN(gridStep) || math.IsInf(gridStep, 0) || gridStep < 0 {
			return clikit.Usagef("-grid must be finite and >= 0, got %v", gridStep)
		}
		if uvBits < 0 || uvBits > 16 {
			return clikit.Usagef("-uv-bits must be in [0, 16], got %d", uvBits)
		}

		opts := authormeshrocket.MeshQuantizeOptions{
			PosBits:          posBits,
			GridStep:         gridStep,
			UVBits:           uvBits,
			DropDegenerate:   dropDegenerate,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshrocket.QuantizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mqntResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshquantize"},
			MeshQuantizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d->%d tris, unique %d->%d, maxPosErr=%.4g, rmsPosErr=%.4g)\n",
				rep.Output, rep.Vertices, rep.InputTriangles, rep.OutputTriangles,
				rep.UniquePositionsBefore, rep.UniquePositionsAfter, rep.MaxPosError, rep.RMSPosError)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
