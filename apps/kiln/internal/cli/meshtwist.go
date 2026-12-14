package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtwistCommand = &command{
	name:    "meshtwist",
	args:    "<input.glb>",
	summary: "Helically twist GLB meshes around an axis with configurable deform limits",
	define:  mtwsDefine,
}

type mtwsResult struct {
	result
	author.MeshTwistReport
}

func mtwsDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTwistOptions()
	var (
		axisStr          string
		angle            float64
		limitMin         float64
		limitMax         float64
		curveStr         string
		center           bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "twist `axis`: x, y or z (case-insensitive)")
	fs.Float64Var(&angle, "angle", defaults.Angle, "total twist `degrees` across the active deform range ([-3600, 3600])")
	fs.Float64Var(&limitMin, "limit-min", defaults.LimitMin, "normalized lower deform `limit` along the twist axis ([0, 1))")
	fs.Float64Var(&limitMax, "limit-max", defaults.LimitMax, "normalized upper deform `limit` along the twist axis ((limit-min, 1])")
	fs.StringVar(&curveStr, "curve", defaults.Curve, "twist progression `curve`: linear, smooth or ease-in")
	fs.BoolVar(&center, "center", defaults.Center, "twist around the mesh bounding-box center on the transverse axes")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after twisting")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshtwist takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtwist needs -o <output.glb>")
		}

		axis, err := author.ParseMeshTwistAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < -3600 || angle > 3600 {
			return usagef("-angle must be finite and in [-3600, 3600], got %v", angle)
		}
		if math.IsNaN(limitMin) || math.IsInf(limitMin, 0) ||
			math.IsNaN(limitMax) || math.IsInf(limitMax, 0) ||
			limitMin < 0 || limitMax > 1 || limitMin >= limitMax {
			return usagef("-limit-min and -limit-max must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", limitMin, limitMax)
		}
		curve, err := author.ParseMeshTwistCurve(curveStr)
		if err != nil {
			return usagef("-curve: %v", err)
		}

		opts := author.MeshTwistOptions{
			Axis:             axis,
			Angle:            angle,
			LimitMin:         limitMin,
			LimitMax:         limitMax,
			Curve:            curve,
			Center:           center,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := author.TwistMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtwsResult{
			result:          result{Version: jsonVersion, Command: "meshtwist"},
			MeshTwistReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d verts, axis=%s, angle=%.4gdeg, curve=%s, limits=[%.4g,%.4g], maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed,
				rep.Axis, rep.AngleDeg, rep.Curve, rep.LimitMin, rep.LimitMax, rep.MaxDisplacement)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
