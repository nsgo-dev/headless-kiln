package texf

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexflowCommand = &clikit.Command{
	Name:    "texflow",
	Summary: "Generate 2D-seamless game flow-map and curl-noise vector-field textures",
	Define:  tflwDefine,
}

type tflwResult struct {
	clikit.Result
	mediatrimsheet.TexFlowReport
}

func tflwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		width      int
		height     int
		sizeStr    string
		scale      int
		octaves    int
		strength   float64
		turbulence float64
		angle      float64
		spiral     float64
		centerX    float64
		centerY    float64
		flipY      bool
		blueSpeed  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&modeStr, "mode", string(mediatrimsheet.DefaultTexFlowMode), "flow field `mode` ("+strings.Join(mediatrimsheet.ListTexFlowModes(), ", ")+")")
	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexFlowWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", mediatrimsheet.MinTexFlowDim, mediatrimsheet.MaxTexFlowDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexFlowHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", mediatrimsheet.MinTexFlowDim, mediatrimsheet.MaxTexFlowDim))
	fs.StringVar(&sizeStr, "size", "", fmt.Sprintf("shorthand output size `N|WxH` in pixels (%d..%d; overridden by -width/-height)", mediatrimsheet.MinTexFlowDim, mediatrimsheet.MaxTexFlowDim))
	fs.IntVar(&scale, "scale", mediatrimsheet.DefaultTexFlowScale, fmt.Sprintf("integer periodic curl frequency `scale` (%d..%d)", mediatrimsheet.MinTexFlowScale, mediatrimsheet.MaxTexFlowScale))
	fs.IntVar(&octaves, "octaves", mediatrimsheet.DefaultTexFlowOctaves, fmt.Sprintf("periodic curl fBM `octaves` (%d..%d)", mediatrimsheet.MinTexFlowOctaves, mediatrimsheet.MaxTexFlowOctaves))
	fs.Float64Var(&strength, "strength", mediatrimsheet.DefaultTexFlowStrength, fmt.Sprintf("velocity field magnitude `multiplier` (non-zero, -%g..%g; negative reverses the flow)", mediatrimsheet.MaxTexFlowStrength, mediatrimsheet.MaxTexFlowStrength))
	fs.Float64Var(&turbulence, "turbulence", mediatrimsheet.DefaultTexFlowTurbulence, fmt.Sprintf("curl eddy perturbation `amount` (%g..%g)", mediatrimsheet.MinTexFlowTurbulence, mediatrimsheet.MaxTexFlowTurbulence))
	fs.Float64Var(&angle, "angle", mediatrimsheet.DefaultTexFlowAngle, "flow direction `degrees` (river heading or radial rotation)")
	fs.Float64Var(&spiral, "spiral", mediatrimsheet.DefaultTexFlowSpiral, fmt.Sprintf("inward/outward vortex `spiral` factor (%g..%g)", mediatrimsheet.MinTexFlowSpiral, mediatrimsheet.MaxTexFlowSpiral))
	fs.Float64Var(&centerX, "center-x", mediatrimsheet.DefaultTexFlowCenterX, "normalized horizontal `center` for vortex/radial modes (0..1)")
	fs.Float64Var(&centerY, "center-y", mediatrimsheet.DefaultTexFlowCenterY, "normalized vertical `center` for vortex/radial modes (0..1)")
	fs.BoolVar(&flipY, "directx", false, "invert the green Y velocity for the DirectX UV convention (V down) instead of OpenGL's (V up)")
	fs.BoolVar(&blueSpeed, "blue-speed", mediatrimsheet.DefaultTexFlowBlueSpeed, "encode flow speed in blue channel (false writes neutral 128)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexFlowSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output flow-map PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex flow takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex flow requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if strings.TrimSpace(sizeStr) != "" {
			sw, sh, err := tflwParseSize(sizeStr)
			if err != nil {
				return clikit.Usagef("-size: %v", err)
			}
			if !set["width"] {
				width = sw
			}
			if !set["height"] {
				height = sh
			}
		}

		mode, err := mediatrimsheet.ParseTexFlowMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tflwCheckIntRange("width", width, mediatrimsheet.MinTexFlowDim, mediatrimsheet.MaxTexFlowDim); err != nil {
			return err
		}
		if err := tflwCheckIntRange("height", height, mediatrimsheet.MinTexFlowDim, mediatrimsheet.MaxTexFlowDim); err != nil {
			return err
		}
		if err := tflwCheckIntRange("scale", scale, mediatrimsheet.MinTexFlowScale, mediatrimsheet.MaxTexFlowScale); err != nil {
			return err
		}
		if err := tflwCheckIntRange("octaves", octaves, mediatrimsheet.MinTexFlowOctaves, mediatrimsheet.MaxTexFlowOctaves); err != nil {
			return err
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength == 0 || math.Abs(strength) > mediatrimsheet.MaxTexFlowStrength {
			return clikit.Usagef("-strength must be non-zero and within [-%g, %g], got %v", mediatrimsheet.MaxTexFlowStrength, mediatrimsheet.MaxTexFlowStrength, strength)
		}
		if err := tflwCheckFloatRange("turbulence", turbulence, mediatrimsheet.MinTexFlowTurbulence, mediatrimsheet.MaxTexFlowTurbulence); err != nil {
			return err
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tflwCheckFloatRange("spiral", spiral, mediatrimsheet.MinTexFlowSpiral, mediatrimsheet.MaxTexFlowSpiral); err != nil {
			return err
		}
		if err := tflwCheckFloatRange("center-x", centerX, 0, 1); err != nil {
			return err
		}
		if err := tflwCheckFloatRange("center-y", centerY, 0, 1); err != nil {
			return err
		}

		opts := mediatrimsheet.TexFlowOptions{
			Mode:       mode,
			Width:      width,
			Height:     height,
			Scale:      scale,
			Octaves:    octaves,
			Strength:   strength,
			Turbulence: turbulence,
			Angle:      angle,
			Spiral:     spiral,
			CenterX:    centerX,
			CenterY:    centerY,
			FlipY:      flipY,
			BlueSpeed:  blueSpeed,
			Seed:       seed,
		}

		report, err := mediatrimsheet.GenerateTexFlowFile(out, opts)
		if err != nil {
			return err
		}

		doc := tflwResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texflow"},
			TexFlowReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %dx%d, scale=%d, octaves=%d, speed=%.3f/%.3f, div=%.4f, seam=%.4f)\n",
				report.Output, report.Mode, report.Width, report.Height,
				report.Scale, report.Octaves, report.MeanSpeed, report.MaxSpeed,
				report.MeanDivergence, report.SeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tflwParseSize(raw string) (int, int, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if ws, hs, ok := strings.Cut(s, "x"); ok {
		w, errW := strconv.Atoi(strings.TrimSpace(ws))
		h, errH := strconv.Atoi(strings.TrimSpace(hs))
		if errW != nil || errH != nil {
			return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
		}
		return w, h, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
	}
	return n, n, nil
}

func tflwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tflwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
