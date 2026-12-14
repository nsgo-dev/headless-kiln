package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtaperCommand = &command{
	name:    "meshtaper",
	args:    "<input.glb>",
	summary: "Taper GLB meshes smoothly along an axis with configurable limits and falloff curves",
	define:  mtprDefine,
}

type mtprResult struct {
	result
	author.MeshTaperReport
}

func mtprDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTaperOptions()
	var (
		axisStr          string
		factor           float64
		limitMin         float64
		limitMax         float64
		curveStr         string
		lockAxisStr      string
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "primary taper `axis`: x, y or z (case-insensitive)")
	fs.Float64Var(&factor, "factor", defaults.Factor, "taper `factor` (negative narrows, positive flares)")
	fs.Float64Var(&limitMin, "limit-min", defaults.LimitMin, "lower deform `limit` along axis in [0, limit-max)")
	fs.Float64Var(&limitMax, "limit-max", defaults.LimitMax, "upper deform `limit` along axis in (limit-min, 1]")
	fs.StringVar(&curveStr, "curve", defaults.Curve, "falloff `curve`: linear, smooth, quadratic or bulge")
	fs.StringVar(&lockAxisStr, "lock-axis", defaults.LockAxis, "optional transverse `axis` to keep unscaled: x, y or z (must differ from -axis)")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after tapering")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshtaper takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtaper needs -o <output.glb>")
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) {
			return usagef("-factor must be finite, got %v", factor)
		}
		if math.IsNaN(limitMin) || math.IsInf(limitMin, 0) || math.IsNaN(limitMax) || math.IsInf(limitMax, 0) ||
			limitMin < 0 || limitMax > 1 || limitMin >= limitMax {
			return usagef("-limit-min and -limit-max must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", limitMin, limitMax)
		}

		axis, err := author.ParseMeshTaperAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		curve, err := author.ParseMeshTaperCurve(curveStr)
		if err != nil {
			return usagef("-curve: %v", err)
		}
		lockAxis, err := author.ParseMeshTaperLockAxis(axis, lockAxisStr)
		if err != nil {
			return usagef("-lock-axis: %v", err)
		}

		opts := author.MeshTaperOptions{
			Axis:             axis,
			Factor:           factor,
			LimitMin:         limitMin,
			LimitMax:         limitMax,
			Curve:            curve,
			LockAxis:         lockAxis,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := author.TaperMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtprResult{
			result:          result{Version: jsonVersion, Command: "meshtaper"},
			MeshTaperReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d verts, axis=%s, factor=%.4g, curve=%s, limits=[%.4g,%.4g], maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.Axis,
				rep.Factor, rep.Curve, rep.LimitMin, rep.LimitMax, rep.MaxDisplacement)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
