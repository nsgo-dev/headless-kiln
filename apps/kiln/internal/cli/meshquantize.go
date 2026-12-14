package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshquantizeCommand = &command{
	name:    "meshquantize",
	args:    "<input.glb>",
	summary: "Quantize GLB vertex positions and UVs to fixed-point bit depths or a world grid",
	define:  mqntDefine,
}

type mqntResult struct {
	result
	author.MeshQuantizeReport
}

func mqntDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshQuantizeOptions()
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
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute vertex normals after quantization")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshquantize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshquantize needs -o <output.glb>")
		}
		if posBits < 0 || posBits > 16 {
			return usagef("-pos-bits must be in [0, 16], got %d", posBits)
		}
		if math.IsNaN(gridStep) || math.IsInf(gridStep, 0) || gridStep < 0 {
			return usagef("-grid must be finite and >= 0, got %v", gridStep)
		}
		if uvBits < 0 || uvBits > 16 {
			return usagef("-uv-bits must be in [0, 16], got %d", uvBits)
		}

		opts := author.MeshQuantizeOptions{
			PosBits:          posBits,
			GridStep:         gridStep,
			UVBits:           uvBits,
			DropDegenerate:   dropDegenerate,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := author.QuantizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mqntResult{
			result:             result{Version: jsonVersion, Command: "meshquantize"},
			MeshQuantizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d verts, %d->%d tris, unique %d->%d, maxPosErr=%.4g, rmsPosErr=%.4g)\n",
				rep.Output, rep.Vertices, rep.InputTriangles, rep.OutputTriangles,
				rep.UniquePositionsBefore, rep.UniquePositionsAfter, rep.MaxPosError, rep.RMSPosError)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
