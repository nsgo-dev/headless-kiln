package meshu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshuvtransformCommand = &clikit.Command{
	Name:    "meshuvtransform",
	Args:    "<input.glb>",
	Summary: "Scale, offset, rotate, flip or normalize TEXCOORD_0/TEXCOORD_1 UVs in a GLB",
	Define:  muvtDefine,
}

type muvtResult struct {
	clikit.Result
	authormeshweld.MeshUVTransformReport
}

func muvtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshUVTransformOptions()
	var (
		channel           int
		scaleU            float64
		scaleV            float64
		offsetU           float64
		offsetV           float64
		rotateDeg         float64
		pivotU            float64
		pivotV            float64
		flipU             bool
		flipV             bool
		normalize         bool
		margin            float64
		keepAspect        bool
		recomputeTangents bool
		outPath           string
		asJSON            bool
	)

	fs.IntVar(&channel, "channel", defaults.Channel, "UV channel `index`: 0 for TEXCOORD_0 or 1 for TEXCOORD_1")
	fs.Float64Var(&scaleU, "scale-u", defaults.ScaleU, "horizontal UV tiling `factor` (non-zero)")
	fs.Float64Var(&scaleV, "scale-v", defaults.ScaleV, "vertical UV tiling `factor` (non-zero)")
	fs.Float64Var(&offsetU, "offset-u", defaults.OffsetU, "horizontal UV translation `offset`")
	fs.Float64Var(&offsetV, "offset-v", defaults.OffsetV, "vertical UV translation `offset`")
	fs.Float64Var(&rotateDeg, "rotate", defaults.RotateDeg, "counter-clockwise UV rotation in `degrees` around the pivot")
	fs.Float64Var(&pivotU, "pivot-u", defaults.PivotU, "horizontal pivot `coordinate` for scale and rotation")
	fs.Float64Var(&pivotV, "pivot-v", defaults.PivotV, "vertical pivot `coordinate` for scale and rotation")
	fs.BoolVar(&flipU, "flip-u", defaults.FlipU, "mirror U coordinates (1 - u)")
	fs.BoolVar(&flipV, "flip-v", defaults.FlipV, "mirror V coordinates (1 - v) for OpenGL/DirectX conversion")
	fs.BoolVar(&normalize, "normalize", defaults.Normalize, "fit transformed UVs into [margin, 1-margin]^2")
	fs.Float64Var(&margin, "margin", defaults.Margin, "border padding `fraction` in [0, 0.25] when -normalize is enabled")
	fs.BoolVar(&keepAspect, "keep-aspect", defaults.KeepAspect, "preserve UV aspect ratio when -normalize is enabled")
	fs.BoolVar(&recomputeTangents, "recompute-tangents", defaults.RecomputeTangents, "refresh vertex TANGENT vectors after UV transformation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshuvtransform takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshuvtransform needs -o <output.glb>")
		}
		if channel != 0 && channel != 1 {
			return clikit.Usagef("-channel must be 0 or 1, got %d", channel)
		}
		if math.IsNaN(scaleU) || math.IsInf(scaleU, 0) || scaleU == 0 {
			return clikit.Usagef("-scale-u must be finite and non-zero, got %v", scaleU)
		}
		if math.IsNaN(scaleV) || math.IsInf(scaleV, 0) || scaleV == 0 {
			return clikit.Usagef("-scale-v must be finite and non-zero, got %v", scaleV)
		}
		if math.IsNaN(offsetU) || math.IsInf(offsetU, 0) {
			return clikit.Usagef("-offset-u must be finite, got %v", offsetU)
		}
		if math.IsNaN(offsetV) || math.IsInf(offsetV, 0) {
			return clikit.Usagef("-offset-v must be finite, got %v", offsetV)
		}
		if math.IsNaN(rotateDeg) || math.IsInf(rotateDeg, 0) {
			return clikit.Usagef("-rotate must be finite, got %v", rotateDeg)
		}
		if math.IsNaN(pivotU) || math.IsInf(pivotU, 0) {
			return clikit.Usagef("-pivot-u must be finite, got %v", pivotU)
		}
		if math.IsNaN(pivotV) || math.IsInf(pivotV, 0) {
			return clikit.Usagef("-pivot-v must be finite, got %v", pivotV)
		}
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 || margin > 0.25 {
			return clikit.Usagef("-margin must be in [0, 0.25], got %v", margin)
		}

		opts := authormeshweld.MeshUVTransformOptions{
			Channel:           channel,
			ScaleU:            scaleU,
			ScaleV:            scaleV,
			OffsetU:           offsetU,
			OffsetV:           offsetV,
			RotateDeg:         rotateDeg,
			PivotU:            pivotU,
			PivotV:            pivotV,
			FlipU:             flipU,
			FlipV:             flipV,
			Normalize:         normalize,
			Margin:            margin,
			KeepAspect:        keepAspect,
			RecomputeTangents: recomputeTangents,
		}

		rep, err := authormeshweld.UVTransformMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := muvtResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "meshuvtransform"},
			MeshUVTransformReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d uvs, ch=%d, uv=[%.4g,%.4g]..[%.4g,%.4g])\n",
				rep.Output, rep.PrimitivesProcessed, rep.UVsTransformed, rep.Channel,
				rep.UVMinAfter[0], rep.UVMinAfter[1], rep.UVMaxAfter[0], rep.UVMaxAfter[1])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
