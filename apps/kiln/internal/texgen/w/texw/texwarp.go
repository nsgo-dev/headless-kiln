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
	Summary: "Warp a texture with procedural UV distortion (wave, ripple, bulge/pinch, FBM turbulence, polar ring, or cartesian unwrap)",
	Define:  twarpDefine,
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
		asJSON   bool
	)
	fs.StringVar(&inPath, "in", "", "input image `file` (required)")
	fs.StringVar(&outPath, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&mode, "mode", mediatexwear.TexWarpModeWave, "warp `mode`: wave, ripple, bulge, turbulence, polar, or cartesian")
	fs.Float64Var(&strength, "strength", 0.05, "distortion `strength` in [-2..2] (negative pinches in bulge mode)")
	fs.Float64Var(&freq, "frequency", 4.0, "wave, ripple, or turbulence `frequency` (>0)")
	fs.Float64Var(&phase, "phase", 0, "phase `offset` in radians")
	fs.Float64Var(&radius, "radius", 0.5, "normalized effect `radius` in (0..2] for bulge, polar, and cartesian modes")
	fs.Float64Var(&centerX, "center-x", 0.5, "normalized horizontal `center` in [0..1]")
	fs.Float64Var(&centerY, "center-y", 0.5, "normalized vertical `center` in [0..1]")
	fs.StringVar(&border, "border", mediatexwear.TexWarpBorderWrap, "out-of-bounds `border` mode: wrap, clamp, or transparent")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for turbulence mode")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texwarp takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texwarp needs -in for the input file")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texwarp needs -o for the output file")
		}
		normMode, err := mediatexwear.ParseTexWarpMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be wave, ripple, bulge, turbulence, polar, or cartesian, got %q", mode)
		}
		normBorder, err := mediatexwear.ParseTexWarpBorder(border)
		if err != nil {
			return clikit.Usagef("-border must be wrap, clamp, or transparent, got %q", border)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < -2 || strength > 2 {
			return clikit.Usagef("-strength must be in [-2, 2], got %v", strength)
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
		if math.IsNaN(centerX) || math.IsInf(centerX, 0) || centerX < 0 || centerX > 1 {
			return clikit.Usagef("-center-x must be in [0, 1], got %v", centerX)
		}
		if math.IsNaN(centerY) || math.IsInf(centerY, 0) || centerY < 0 || centerY > 1 {
			return clikit.Usagef("-center-y must be in [0, 1], got %v", centerY)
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

		report, err := mediatexwear.TexWarpFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := twarpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwarp"},
			TexWarpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, strength=%.3f, freq=%.2f, border=%s, meanDisp=%.6f, maxDisp=%.6f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, report.Strength, report.Frequency, report.Border,
				report.MeanDisplacement, report.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
