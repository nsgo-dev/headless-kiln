package clirestored

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var fitscaleCommand = &cliassemble2.Command{
	Name:    "fitscale",
	Args:    "<input.glb>",
	Summary: "Calibrate real-world scale, bounding-box fit, axis orientation, grounding and centering of a GLB asset",
	Define:  fscaDefine,
}

type FscaResult struct {
	clicore.JSONResult
	Sidecars []string `json:"sidecars,omitempty"`
	authornormal.FitScaleReport
}

func fscaDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		height   float64
		width    float64
		depth    float64
		fitMax   float64
		fitBox   string
		stretch  bool
		scale    float64
		zUpToYUp bool
		yawDeg   float64
		ground   bool
		centerXZ bool
		centerY  bool
		out      string
		asJSON   bool
	)

	fs.Float64Var(&height, "height", 0, "uniformly scale so resulting Y height equals `metres` (> 0)")
	fs.Float64Var(&width, "width", 0, "uniformly scale so resulting X width equals `metres` (> 0)")
	fs.Float64Var(&depth, "depth", 0, "uniformly scale so resulting Z depth equals `metres` (> 0)")
	fs.Float64Var(&fitMax, "fit", 0, "uniformly scale so max(X, Y, Z) extent equals `metres` (> 0)")
	fs.StringVar(&fitBox, "fit-box", "", "fit inside target `W,H,D` bounding box in metres (uniform unless -stretch is set)")
	fs.BoolVar(&stretch, "stretch", false, "allow non-uniform per-axis scaling with -fit-box")
	fs.Float64Var(&scale, "scale", 0, "explicit uniform scale `factor` when no target dimension is set (> 0; 0 defaults to 1.0)")
	fs.BoolVar(&zUpToYUp, "zup-to-yup", false, "rotate -90 degrees around X to convert Blender/CAD Z-up to glTF Y-up before measuring and scaling")
	fs.Float64Var(&yawDeg, "yaw", 0, "rotate around the Y axis by `degrees` before measuring and scaling")
	fs.BoolVar(&ground, "ground", true, "translate Y so minY equals 0 (mutually exclusive with -center-y)")
	fs.BoolVar(&centerXZ, "center-xz", true, "translate X and Z so centerX and centerZ equal 0")
	fs.BoolVar(&centerY, "center-y", false, "translate Y so centerY equals 0 (mutually exclusive with -ground)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("fitscale takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o is required")
		}

		groundExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "ground" {
				groundExplicit = true
			}
		})
		if centerY {
			if groundExplicit && ground {
				return clicore.Usagef("-ground and -center-y are mutually exclusive")
			}
			if !groundExplicit {
				ground = false
			}
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clicore.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clicore.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clicore.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(fitMax) || math.IsInf(fitMax, 0) || fitMax < 0 {
			return clicore.Usagef("-fit must be finite and >= 0, got %v", fitMax)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0 {
			return clicore.Usagef("-scale must be finite and >= 0, got %v", scale)
		}
		if math.IsNaN(yawDeg) || math.IsInf(yawDeg, 0) {
			return clicore.Usagef("-yaw must be finite, got %v", yawDeg)
		}

		var box [3]float64
		hasBox := false
		if trimmed := strings.TrimSpace(fitBox); trimmed != "" {
			var err error
			box, err = fscaParseBox(trimmed)
			if err != nil {
				return clicore.Usagef("-fit-box: %v", err)
			}
			hasBox = true
		}
		if stretch && !hasBox {
			return clicore.Usagef("-stretch requires -fit-box")
		}

		targetCount := 0
		if height > 0 {
			targetCount++
		}
		if width > 0 {
			targetCount++
		}
		if depth > 0 {
			targetCount++
		}
		if fitMax > 0 {
			targetCount++
		}
		if hasBox {
			targetCount++
		}
		if scale > 0 {
			targetCount++
		}
		if targetCount > 1 {
			return clicore.Usagef("specify at most one of -height, -width, -depth, -fit, -fit-box, or -scale")
		}

		inPath := args[0]
		if stretch {
			rig, err := authornormal.LoadRigInput(inPath)
			if err != nil {
				return err
			}
			if rig != nil {
				return clicore.Usagef("-stretch would break %s; fit it uniformly without -stretch, or rescale the rig with kiln pose rescale", rig.Describe())
			}
		}
		opts := authornormal.FitScaleOptions{
			Height:   height,
			Width:    width,
			Depth:    depth,
			FitMax:   fitMax,
			FitBox:   box,
			Stretch:  stretch,
			Scale:    scale,
			ZUpToYUp: zUpToYUp,
			YawDeg:   yawDeg,
			Ground:   ground,
			CenterXZ: centerXZ,
			CenterY:  centerY,
		}

		model, err := a.KitIO().ModelOut(out)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authornormal.FitScaleGLB(inPath, model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := FscaResult{
			JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "fitscale"},
			FitScaleReport: rep,
		}
		if err := model.Save(&doc.JSONResult); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (scale=[%.4g, %.4g, %.4g], translate=[%.4g, %.4g, %.4g], size=[%.4g, %.4g, %.4g], verts=%d, tris=%d)\n",
				rep.Output,
				rep.ScaleFactor[0], rep.ScaleFactor[1], rep.ScaleFactor[2],
				rep.Translation[0], rep.Translation[1], rep.Translation[2],
				rep.BoundsAfter.Size[0], rep.BoundsAfter.Size[1], rep.BoundsAfter.Size[2],
				rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func fscaParseBox(s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want W,H,D with three positive numbers, got %q", s)
	}
	var out [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return [3]float64{}, fmt.Errorf("component %d must be a positive finite number, got %q", i+1, part)
		}
		out[i] = v
	}
	return out, nil
}
