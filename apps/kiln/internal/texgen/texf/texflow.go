package texf

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexflowCommand = &clikit.Command{
	Name:    "texflow",
	Summary: "Generate 2D-seamless game flow-map and curl-noise vector-field textures",
	Define:  tflwDefine,
}

type tflwResult struct {
	clikit.Result
	media.TexFlowReport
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

	fs.StringVar(&modeStr, "mode", string(media.DefaultTexFlowMode), "flow field `mode` ("+strings.Join(media.ListTexFlowModes(), ", ")+")")
	fs.IntVar(&width, "width", media.DefaultTexFlowWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", media.MinTexFlowDim, media.MaxTexFlowDim))
	fs.IntVar(&height, "height", media.DefaultTexFlowHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", media.MinTexFlowDim, media.MaxTexFlowDim))
	fs.StringVar(&sizeStr, "size", "", fmt.Sprintf("shorthand output size `N|WxH` in pixels (%d..%d; overridden by -width/-height)", media.MinTexFlowDim, media.MaxTexFlowDim))
	fs.IntVar(&scale, "scale", media.DefaultTexFlowScale, fmt.Sprintf("integer periodic curl frequency `scale` (%d..%d)", media.MinTexFlowScale, media.MaxTexFlowScale))
	fs.IntVar(&octaves, "octaves", media.DefaultTexFlowOctaves, fmt.Sprintf("periodic curl fBM `octaves` (%d..%d)", media.MinTexFlowOctaves, media.MaxTexFlowOctaves))
	fs.Float64Var(&strength, "strength", media.DefaultTexFlowStrength, fmt.Sprintf("velocity field magnitude `multiplier` (> 0..%g)", media.MaxTexFlowStrength))
	fs.Float64Var(&turbulence, "turbulence", media.DefaultTexFlowTurbulence, fmt.Sprintf("curl eddy perturbation `amount` (%g..%g)", media.MinTexFlowTurbulence, media.MaxTexFlowTurbulence))
	fs.Float64Var(&angle, "angle", media.DefaultTexFlowAngle, "flow direction `degrees` (river heading or radial rotation)")
	fs.Float64Var(&spiral, "spiral", media.DefaultTexFlowSpiral, fmt.Sprintf("inward/outward vortex `spiral` factor (%g..%g)", media.MinTexFlowSpiral, media.MaxTexFlowSpiral))
	fs.Float64Var(&centerX, "center-x", media.DefaultTexFlowCenterX, "normalized horizontal `center` for vortex/radial modes (0..1)")
	fs.Float64Var(&centerY, "center-y", media.DefaultTexFlowCenterY, "normalized vertical `center` for vortex/radial modes (0..1)")
	fs.BoolVar(&flipY, "flip-y", false, "invert green channel Y velocity for DirectX vs OpenGL UV conventions")
	fs.BoolVar(&blueSpeed, "blue-speed", media.DefaultTexFlowBlueSpeed, "encode flow speed in blue channel (false writes neutral 128)")
	fs.Int64Var(&seed, "seed", media.DefaultTexFlowSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output flow-map PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texflow takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texflow requires -o <output.png>")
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

		mode, err := media.ParseTexFlowMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tflwCheckIntRange("width", width, media.MinTexFlowDim, media.MaxTexFlowDim); err != nil {
			return err
		}
		if err := tflwCheckIntRange("height", height, media.MinTexFlowDim, media.MaxTexFlowDim); err != nil {
			return err
		}
		if err := tflwCheckIntRange("scale", scale, media.MinTexFlowScale, media.MaxTexFlowScale); err != nil {
			return err
		}
		if err := tflwCheckIntRange("octaves", octaves, media.MinTexFlowOctaves, media.MaxTexFlowOctaves); err != nil {
			return err
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 || strength > media.MaxTexFlowStrength {
			return clikit.Usagef("-strength must be > 0 and <= %g, got %v", media.MaxTexFlowStrength, strength)
		}
		if err := tflwCheckFloatRange("turbulence", turbulence, media.MinTexFlowTurbulence, media.MaxTexFlowTurbulence); err != nil {
			return err
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tflwCheckFloatRange("spiral", spiral, media.MinTexFlowSpiral, media.MaxTexFlowSpiral); err != nil {
			return err
		}
		if err := tflwCheckFloatRange("center-x", centerX, 0, 1); err != nil {
			return err
		}
		if err := tflwCheckFloatRange("center-y", centerY, 0, 1); err != nil {
			return err
		}

		opts := media.TexFlowOptions{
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

		report, err := media.GenerateTexFlowFile(out, opts)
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
