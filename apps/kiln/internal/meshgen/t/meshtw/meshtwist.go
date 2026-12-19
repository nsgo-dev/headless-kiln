package meshtw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtwistCommand = &clikit.Command{
	Name:    "meshtwist",
	Args:    "<input.glb>",
	Summary: "Helically twist GLB meshes around an axis with configurable deform limits",
	Define:  mtwsDefine,
}

type mtwsResult struct {
	clikit.Result
	authormeshchair.MeshTwistReport
}

func mtwsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshTwistOptions()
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
			return clikit.Usagef("meshtwist takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshtwist needs -o <output.glb>")
		}

		axis, err := authormeshchair.ParseMeshTwistAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < -3600 || angle > 3600 {
			return clikit.Usagef("-angle must be finite and in [-3600, 3600], got %v", angle)
		}
		if math.IsNaN(limitMin) || math.IsInf(limitMin, 0) ||
			math.IsNaN(limitMax) || math.IsInf(limitMax, 0) ||
			limitMin < 0 || limitMax > 1 || limitMin >= limitMax {
			return clikit.Usagef("-limit-min and -limit-max must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", limitMin, limitMax)
		}
		curve, err := authormeshchair.ParseMeshTwistCurve(curveStr)
		if err != nil {
			return clikit.Usagef("-curve: %v", err)
		}

		opts := authormeshchair.MeshTwistOptions{
			Axis:             axis,
			Angle:            angle,
			LimitMin:         limitMin,
			LimitMax:         limitMax,
			Curve:            curve,
			Center:           center,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshchair.TwistMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mtwsResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtwist"},
			MeshTwistReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, axis=%s, angle=%.4gdeg, curve=%s, limits=[%.4g,%.4g], maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed,
				rep.Axis, rep.AngleDeg, rep.Curve, rep.LimitMin, rep.LimitMax, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
