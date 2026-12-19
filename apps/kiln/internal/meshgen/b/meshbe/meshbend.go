package meshbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbendCommand = &clikit.Command{
	Name:    "meshbend",
	Args:    "<input.glb>",
	Summary: "Bend GLB meshes smoothly into circular arcs along a configurable axis and direction",
	Define:  mbndArcDefine,
}

type mbndArcResult struct {
	clikit.Result
	authorseamrepair.MeshBendReport
}

func mbndArcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBendOptions()
	var (
		axisStr          string
		bendAxisStr      string
		angle            float64
		limitMin         float64
		limitMax         float64
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&axisStr, "axis", defaults.Axis, "longitudinal `axis` along which the mesh stretches: x, y or z")
	fs.StringVar(&bendAxisStr, "bend-axis", "", "transverse `axis` toward which the mesh curves: x, y or z (default: y for x/z, z for y)")
	fs.Float64Var(&angle, "angle", defaults.Angle, "total bend arc `angle` in degrees across the active deform span [-360, 360]")
	fs.Float64Var(&limitMin, "limit-min", defaults.LimitMin, "lower deform limit `fraction` in [0, 1) along -axis")
	fs.Float64Var(&limitMax, "limit-max", defaults.LimitMax, "upper deform limit `fraction` in (0, 1] along -axis")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after bending")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshbend takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshbend needs -o <output.glb>")
		}

		axis, err := authorseamrepair.ParseMeshBendAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		var bendAxis string
		if strings.TrimSpace(bendAxisStr) != "" {
			bendAxis, err = authorseamrepair.ParseMeshBendAxis(bendAxisStr)
			if err != nil {
				return clikit.Usagef("-bend-axis: %v", err)
			}
			if bendAxis == axis {
				return clikit.Usagef("-bend-axis %q must differ from -axis %q", bendAxis, axis)
			}
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle < -360 || angle > 360 {
			return clikit.Usagef("-angle must be in [-360, 360], got %v", angle)
		}
		if math.IsNaN(limitMin) || math.IsInf(limitMin, 0) ||
			math.IsNaN(limitMax) || math.IsInf(limitMax, 0) ||
			limitMin < 0 || limitMax > 1 || limitMin >= limitMax {
			return clikit.Usagef("-limit-min and -limit-max must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", limitMin, limitMax)
		}

		opts := authorseamrepair.MeshBendOptions{
			Axis:             axis,
			BendAxis:         bendAxis,
			Angle:            angle,
			LimitMin:         limitMin,
			LimitMax:         limitMax,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authorseamrepair.BendMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mbndArcResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbend"},
			MeshBendReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, axis=%s->%s, angle=%.4gdeg, radius=%.4g, limits=[%.4g,%.4g], maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.Axis, rep.BendAxis,
				rep.AngleDeg, rep.Radius, rep.LimitMin, rep.LimitMax, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
