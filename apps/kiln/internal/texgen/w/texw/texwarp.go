package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwarpCommand = &clikit.Command{
	Name:    "texwarp",
	Args:    "<input.png>",
	Summary: "Warp a texture with procedural UV distortion (wave, ripple, bulge/pinch, swirl, barrel/pincushion, FBM turbulence, polar ring, or cartesian unwrap)",
	Define:  clikit.OneInput(twarpDefine),
}

type twarpResult struct {
	clikit.Result
	mediatexwear.TexWarpReport
}

func twarpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath   string
		outPath  string
		mode     string
		strength float64
		freq     float64
		phase    float64
		radius   float64
		centerX  float64
		centerY  float64
		border   string
		seed     int64
		angle    float64
		circular bool
		mix      float64
		asJSON   bool
	)
	fs.StringVar(&inPath, "in", "", "input image `file` (the same as the argument)")
	fs.StringVar(&outPath, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", mediatexwear.TexWarpModeWave, "warp `mode`: wave, ripple (rings), bulge, swirl, barrel (lens distortion), turbulence, polar, or cartesian")
	fs.Float64Var(&strength, "strength", 0.05, "distortion `strength` in [-3..3]: how far wave, ripple and turbulence push a pixel, as a fraction of the image, and the exponent of bulge and the scale of barrel at the edge (negative pinches in bulge mode and bows inward, a pincushion, in barrel mode; swirl takes -angle)")
	fs.Float64Var(&freq, "frequency", 4.0, "wave, ripple, or turbulence `frequency` (>0)")
	fs.Float64Var(&phase, "phase", 0, "phase `offset` in radians")
	fs.Float64Var(&radius, "radius", 0.5, "normalized effect `radius` in (0..2] for bulge, swirl, polar, and cartesian modes")
	fs.Float64Var(&centerX, "center-x", 0.5, "normalized horizontal `center` (0 left edge, 1 right edge)")
	fs.Float64Var(&centerY, "center-y", 0.5, "normalized vertical `center` (0 top edge, 1 bottom edge)")
	fs.StringVar(&border, "border", mediatexwear.TexWarpBorderWrap, "out-of-bounds `border` mode: wrap, clamp, or transparent")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for turbulence mode")
	fs.Float64Var(&angle, "angle", 180, "swirl mode: twist at the center in `degrees` (-1440..1440)")
	fs.BoolVar(&circular, "circular", false, "measure -radius and -strength by the shorter side on both axes, so a non-square image gets circles instead of ellipses; swirl and barrel always do")
	fs.Float64Var(&mix, "mix", 1, "blend `factor` with the original image (0..1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func([]string) error {
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texwarp needs -o for the output file")
		}
		normMode, err := mediatexwear.ParseTexWarpMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be wave, ripple, bulge, swirl, barrel, turbulence, polar, or cartesian, got %q", mode)
		}
		normBorder, err := mediatexwear.ParseTexWarpBorder(border)
		if err != nil {
			return clikit.Usagef("-border must be wrap, clamp, or transparent, got %q", border)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || math.Abs(strength) > mediatexwear.TexWarpMaxStrength {
			return clikit.Usagef("-strength must be in [-3, 3], got %v", strength)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if normMode == mediatexwear.TexWarpModeSwirl && set["strength"] {
			return clikit.Usagef("-mode swirl turns the image by -angle and takes no -strength")
		}
		if normMode != mediatexwear.TexWarpModeSwirl && set["angle"] {
			return clikit.Usagef("-angle is how far -mode swirl turns the image; -mode %s takes -strength", normMode)
		}
		if math.IsNaN(angle) || angle < -1440 || angle > 1440 {
			return clikit.Usagef("-angle must be in [-1440, 1440], got %v", angle)
		}
		if math.IsNaN(mix) || mix < 0 || mix > 1 {
			return clikit.Usagef("-mix must be in [0, 1], got %v", mix)
		}
		if math.IsNaN(freq) || math.IsInf(freq, 0) || freq <= 0 {
			return clikit.Usagef("-frequency must be greater than 0, got %v", freq)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 || radius > 2 {
			return clikit.Usagef("-radius must be in (0, 2], got %v", radius)
		}
		if math.IsNaN(centerX) || math.IsInf(centerX, 0) {
			return clikit.Usagef("-center-x must be finite, got %v", centerX)
		}
		if math.IsNaN(centerY) || math.IsInf(centerY, 0) {
			return clikit.Usagef("-center-y must be finite, got %v", centerY)
		}

		opts := mediatexwear.DefaultTexWarpOptions()
		opts.Mode = normMode
		opts.Strength = strength
		opts.Frequency = freq
		opts.Phase = phase
		opts.Radius = radius
		opts.CenterX = centerX
		opts.CenterY = centerY
		opts.Border = normBorder
		opts.Seed = seed
		opts.Angle = angle
		opts.Circular = circular
		opts.Mix = mix

		report, err := mediatexwear.TexWarpFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := twarpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwarp"},
			TexWarpReport: report,
		}
		if !asJSON {
			amount := fmt.Sprintf("strength=%.3f", report.Strength)
			if report.Mode == mediatexwear.TexWarpModeSwirl {
				amount = fmt.Sprintf("angle=%g", report.Angle)
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, %s, freq=%.2f, border=%s, meanDisp=%.6f, maxDisp=%.6f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, amount, report.Frequency, report.Border,
				report.MeanDisplacement, report.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
