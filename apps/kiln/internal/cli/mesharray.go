package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var mesharrayCommand = &command{
	name:    "mesharray",
	args:    "<input.glb>",
	summary: "Duplicate a GLB mesh in a linear row, radial ring, or 2D grid (Blender Array modifier)",
	define:  marrModDefine,
}

type marrModResult struct {
	result
	author.MeshArrayModReport
}

func marrModDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshArrayModOptions()
	var (
		modeStr      string
		count        int
		cols         int
		rows         int
		ox, oy, oz   float64
		rx, ry, rz   float64
		radius       float64
		arcDeg       float64
		axisStr      string
		alignTangent bool
		stepRotY     float64
		stepScale    float64
		jitter       float64
		seed         int64
		outPath      string
		asJSON       bool
	)

	fs.StringVar(&modeStr, "mode", defaults.Mode, "array `mode`: linear, radial, or grid")
	fs.IntVar(&count, "count", defaults.Count, "copy `count` for linear and radial modes (1..256)")
	fs.IntVar(&cols, "cols", defaults.Cols, "grid `columns` along X for grid mode (1..64)")
	fs.IntVar(&rows, "rows", defaults.Rows, "grid `rows` along Z for grid mode (1..64)")
	fs.Float64Var(&ox, "ox", 0, "constant X offset per copy in `metres`")
	fs.Float64Var(&oy, "oy", 0, "constant Y offset per copy in `metres`")
	fs.Float64Var(&oz, "oz", 0, "constant Z offset per copy in `metres`")
	fs.Float64Var(&rx, "rx", 0, "bounding-box-relative X `factor` (defaults to 1 in linear/grid when all offsets are 0)")
	fs.Float64Var(&ry, "ry", 0, "bounding-box-relative Y `factor`")
	fs.Float64Var(&rz, "rz", 0, "bounding-box-relative Z `factor` (defaults to 1 in grid when all offsets are 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "circle radius in `metres` for radial mode (>= 0)")
	fs.Float64Var(&arcDeg, "arc", defaults.ArcDeg, "angular sweep in `degrees` for radial mode (-360..360, non-zero)")
	fs.StringVar(&axisStr, "axis", defaults.Axis, "rotation `axis` for radial mode: x, y, or z")
	fs.BoolVar(&alignTangent, "align-tangent", defaults.AlignTangent, "rotate each radial copy to face outward/tangentially around the ring")
	fs.Float64Var(&stepRotY, "step-rot-y", defaults.StepRotY, "incremental Y rotation in `degrees` per linear step")
	fs.Float64Var(&stepScale, "step-scale", defaults.StepScale, "incremental uniform `scale` multiplier per linear step (0.1..5.0)")
	fs.Float64Var(&jitter, "jitter", defaults.Jitter, "seeded random position jitter amplitude in `metres` (>= 0)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for jitter")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("mesharray takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("mesharray needs -o <output.glb>")
		}

		mode, err := author.ParseMeshArrayModMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		axis, err := author.ParseMeshArrayModAxis(axisStr)
		if err != nil {
			return usagef("-axis: %v", err)
		}
		if count < 1 || count > 256 {
			return usagef("-count must be in 1..256, got %d", count)
		}
		if cols < 1 || cols > 64 {
			return usagef("-cols must be in 1..64, got %d", cols)
		}
		if rows < 1 || rows > 64 {
			return usagef("-rows must be in 1..64, got %d", rows)
		}
		for _, fc := range []struct {
			name string
			val  float64
		}{
			{"-ox", ox}, {"-oy", oy}, {"-oz", oz},
			{"-rx", rx}, {"-ry", ry}, {"-rz", rz},
			{"-step-rot-y", stepRotY},
		} {
			if math.IsNaN(fc.val) || math.IsInf(fc.val, 0) {
				return usagef("%s must be finite, got %v", fc.name, fc.val)
			}
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if math.IsNaN(arcDeg) || math.IsInf(arcDeg, 0) || arcDeg == 0 || arcDeg < -360 || arcDeg > 360 {
			return usagef("-arc must be finite, non-zero, and in -360..360, got %v", arcDeg)
		}
		if math.IsNaN(stepScale) || math.IsInf(stepScale, 0) || stepScale < 0.1 || stepScale > 5.0 {
			return usagef("-step-scale must be finite and in 0.1..5.0, got %v", stepScale)
		}
		if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0 {
			return usagef("-jitter must be finite and >= 0, got %v", jitter)
		}

		opts := author.MeshArrayModOptions{
			Mode:         mode,
			Count:        count,
			Cols:         cols,
			Rows:         rows,
			Offset:       [3]float64{ox, oy, oz},
			Relative:     [3]float64{rx, ry, rz},
			Radius:       radius,
			ArcDeg:       arcDeg,
			HasArc:       true,
			Axis:         axis,
			AlignTangent: alignTangent,
			StepRotY:     stepRotY,
			StepScale:    stepScale,
			HasStepScale: true,
			Jitter:       jitter,
			Seed:         seed,
		}

		rep, err := author.ArrayMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := marrModResult{
			result:             result{Version: jsonVersion, Command: "mesharray"},
			MeshArrayModReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d instances, verts %d->%d, tris %d->%d, mode=%s)\n",
				rep.Output, rep.PrimitivesProcessed, rep.InstancesCreated,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter, rep.Mode)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
