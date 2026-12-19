package clipose

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var MeshspherizeCommand = &cliassemble2.Command{
	Name:    "meshspherize",
	Args:    "<input.glb>",
	Summary: "Cast or spherize GLB meshes onto a sphere, cylinder or cuboid (Blender Cast / To Sphere)",
	Define:  msphDefine,
}

type MsphResult struct {
	clicore.JSONResult
	authormeshchair.MeshSpherizeReport
}

func msphDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshSpherizeOptions()
	var (
		shapeStr         string
		factor           float64
		radius           float64
		axisStr          string
		axesStr          string
		centerStr        string
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&shapeStr, "shape", defaults.Shape, "target projection `shape`: sphere, cylinder or cuboid")
	fs.Float64Var(&factor, "factor", defaults.Factor, "blend `factor` between original (0) and target shape (1), range [-1, 2]")
	fs.Float64Var(&radius, "radius", defaults.Radius, "target radius in `metres` (0 uses mean radial distance from center)")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "cylinder alignment `axis`: x, y or z (used when -shape cylinder)")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` mask: combination of x, y, z (case-insensitive)")
	fs.StringVar(&centerStr, "center", defaults.Center, "projection `center`: bounds, centroid or origin")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after projection")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshspherize takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("meshspherize needs -o <output.glb>")
		}

		shape, err := authormeshchair.ParseMeshSpherizeShape(shapeStr)
		if err != nil {
			return clicore.Usagef("-shape: %v", err)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < -1.0 || factor > 2.0 {
			return clicore.Usagef("-factor must be finite and in [-1, 2], got %v", factor)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		axis, err := authorcore.ParseMeshSpherizeAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		axes, err := authormeshchair.ParseMeshSpherizeAxes(axesStr)
		if err != nil {
			return clicore.Usagef("-axes: %v", err)
		}
		center, err := authormeshchair.ParseMeshSpherizeCenter(centerStr)
		if err != nil {
			return clicore.Usagef("-center: %v", err)
		}

		opts := authormeshchair.MeshSpherizeOptions{
			Shape:            shape,
			Factor:           factor,
			Radius:           radius,
			Axis:             axis,
			Axes:             axes,
			Center:           center,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := authormeshchair.SpherizeMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := MsphResult{
			JSONResult:         clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshspherize"},
			MeshSpherizeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts, shape=%s, factor=%.4g, radius=%.4g, axes=%s, center=%s, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.Shape,
				rep.Factor, rep.TargetRadius, rep.Axes, rep.Center, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
