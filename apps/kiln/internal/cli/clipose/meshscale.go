package clipose

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var MeshscaleCommand = &cliassemble2.Command{
	Name:    "meshscale",
	Args:    "<input.glb>",
	Summary: "Bake physical-unit conversion, uniform or non-uniform scaling, and mirrored winding fixes into a GLB mesh",
	Define:  msclDefine,
}

type MsclResult struct {
	clicore.JSONResult
	authornormal.MeshScaleReport
}

func msclDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		scale    float64
		sx       float64
		sy       float64
		sz       float64
		unitStr  string
		pivotStr string
		outPath  string
		asJSON   bool
	)

	fs.Float64Var(&scale, "scale", 1.0, "uniform scale `factor` applied to axes without an explicit override")
	fs.Float64Var(&sx, "sx", 0, "optional X-axis scale `factor` overriding -scale")
	fs.Float64Var(&sy, "sy", 0, "optional Y-axis scale `factor` overriding -scale")
	fs.Float64Var(&sz, "sz", 0, "optional Z-axis scale `factor` overriding -scale")
	fs.StringVar(&unitStr, "unit", string(authornormal.MeshScaleUnitNone), "physical unit conversion `preset`: none, cm-to-m, mm-to-m, inch-to-m, ft-to-m, m-to-cm or m-to-mm")
	fs.StringVar(&pivotStr, "pivot", string(authornormal.MeshScalePivotOrigin), "scaling reference `pivot`: origin, center or bottom-center")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshscale takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("meshscale needs -o <output.glb>")
		}
		unit, err := authornormal.ParseMeshScaleUnit(unitStr)
		if err != nil {
			return clicore.Usagef("-unit: %v", err)
		}
		pivot, err := authornormal.ParseMeshScalePivot(pivotStr)
		if err != nil {
			return clicore.Usagef("-pivot: %v", err)
		}

		var hasSX, hasSY, hasSZ bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "sx":
				hasSX = true
			case "sy":
				hasSY = true
			case "sz":
				hasSZ = true
			}
		})

		if math.IsNaN(scale) || math.IsInf(scale, 0) {
			return clicore.Usagef("-scale must be finite, got %v", scale)
		}
		for _, fc := range []struct {
			name string
			set  bool
			val  float64
		}{
			{"-sx", hasSX, sx},
			{"-sy", hasSY, sy},
			{"-sz", hasSZ, sz},
		} {
			if !fc.set {
				continue
			}
			if math.IsNaN(fc.val) || math.IsInf(fc.val, 0) {
				return clicore.Usagef("%s must be finite, got %v", fc.name, fc.val)
			}
			if math.Abs(fc.val) < 1e-9 {
				return clicore.Usagef("%s must be non-zero, got %v", fc.name, fc.val)
			}
		}
		if (!hasSX || !hasSY || !hasSZ) && math.Abs(scale) < 1e-9 {
			return clicore.Usagef("-scale must be non-zero, got %v", scale)
		}

		rig, err := authornormal.LoadRigInput(args[0])
		if err != nil {
			return err
		}
		if rig != nil {
			axis := func(set bool, v float64) float64 {
				if set {
					return v
				}
				return scale
			}
			x, y, z := axis(hasSX, sx), axis(hasSY, sy), axis(hasSZ, sz)
			if x != y || y != z || x < 0 {
				return clicore.Usagef("%s is %s, which a non-uniform or mirroring scale would break; scale it with one positive -scale or -unit, or rescale the rig with kiln pose rescale", args[0], rig.Describe())
			}
		}

		opts := authornormal.DefaultMeshScaleOptions()
		opts.Unit = unit
		opts.Pivot = pivot
		opts.Scale = scale
		opts.SX, opts.HasSX = sx, hasSX
		opts.SY, opts.HasSY = sy, hasSY
		opts.SZ, opts.HasSZ = sz, hasSZ

		rep, err := authornormal.ScaleMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := MsclResult{
			JSONResult:      clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshscale"},
			MeshScaleReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, scale=[%.4g %.4g %.4g], unit=%s, pivot=%s, windingFlipped=%t)\n",
				rep.Output, rep.Vertices, rep.Triangles,
				rep.AppliedScale[0], rep.AppliedScale[1], rep.AppliedScale[2],
				rep.Unit, rep.Pivot, rep.WindingFlipped)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
