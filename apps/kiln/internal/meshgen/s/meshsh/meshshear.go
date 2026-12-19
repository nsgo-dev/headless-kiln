package meshsh

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshshearCommand = &clikit.Command{
	Name:    "meshshear",
	Args:    "<input.glb>",
	Summary: "Shear or slant GLB meshes along any axis pair with Blender-style deform limits",
	Define:  mshrDefine,
}

type mshrResult struct {
	clikit.Result
	authorcore.MeshShearReport
}

func mshrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshShearOptions()
	var (
		axisStr          string
		shearAxisStr     string
		factor           float64
		angle            float64
		pivotStr         string
		limitMin         float64
		limitMax         float64
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "driving coordinate `axis`: x, y or z")
	fs.StringVar(&shearAxisStr, "shear-axis", "", "displacement `axis`: x, y or z (default: auto perpendicular axis)")
	fs.Float64Var(&factor, "factor", defaults.Factor, "shear slope `factor` tan(angle) (1.0 = 45 deg miter)")
	fs.Float64Var(&angle, "angle", 0, "shear `angle` in degrees within (-85, 85); when non-zero, overrides -factor")
	fs.StringVar(&pivotStr, "pivot", defaults.Pivot, "zero-displacement reference `plane`: min, center or origin")
	fs.Float64Var(&limitMin, "limit-min", defaults.LimitMin, "lower deform `limit` along -axis in [0, 1)")
	fs.Float64Var(&limitMax, "limit-max", defaults.LimitMax, "upper deform `limit` along -axis in (0, 1]")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after shearing")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshshear takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshshear needs -o <output.glb>")
		}

		axis, err := authorcore.ParseMeshShearAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}

		var shearAxis string
		if strings.TrimSpace(shearAxisStr) != "" {
			shearAxis, err = authorcore.ParseMeshShearAxis(shearAxisStr)
			if err != nil {
				return clikit.Usagef("-shear-axis: %v", err)
			}
			if shearAxis == axis {
				return clikit.Usagef("-shear-axis %q must differ from -axis %q", shearAxis, axis)
			}
		}

		if math.IsNaN(factor) || math.IsInf(factor, 0) {
			return clikit.Usagef("-factor must be finite, got %v", factor)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || math.Abs(angle) >= 85 {
			return clikit.Usagef("-angle must be finite and within (-85, 85), got %v", angle)
		}

		pivot, err := authorcore.ParseMeshShearPivot(pivotStr)
		if err != nil {
			return clikit.Usagef("-pivot: %v", err)
		}

		if math.IsNaN(limitMin) || math.IsInf(limitMin, 0) ||
			math.IsNaN(limitMax) || math.IsInf(limitMax, 0) ||
			limitMin < 0 || limitMax > 1 || limitMin >= limitMax {
			return clikit.Usagef("-limit-min and -limit-max must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", limitMin, limitMax)
		}

		opts := authorcore.MeshShearOptions{
			Axis:             axis,
			ShearAxis:        shearAxis,
			Factor:           factor,
			Angle:            angle,
			Pivot:            pivot,
			LimitMin:         limitMin,
			LimitMax:         limitMax,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorcore.ShearMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mshrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshshear"},
			MeshShearReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, axis=%s->%s, factor=%.4g, pivot=%s, limits=[%.3g,%.3g], maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.Axis, rep.ShearAxis,
				rep.Factor, rep.Pivot, rep.LimitMin, rep.LimitMax, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
