package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexradialCommand = &clikit.Command{
	Name:    "texradial",
	Summary: "Synthesize procedural radial particle, shockwave ring, starburst flare, vortex, and magic halo VFX sprites",
	Define:  tradDefine,
}

type tradResult struct {
	clikit.Result
	mediatexsandstone.TexRadialReport
}

func tradDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		shapeStr   string
		falloff    float64
		radius     float64
		thickness  float64
		rays       int
		twist      float64
		noise      float64
		innerColor string
		outerColor string
		alpha      bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexRadialWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexRadialHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim))
	fs.StringVar(&shapeStr, "shape", string(mediatexsandstone.DefaultTexRadialShape), "radial VFX `shape` ("+strings.Join(mediatexsandstone.ListTexRadialShapes(), ", ")+")")
	fs.Float64Var(&falloff, "falloff", mediatexsandstone.DefaultTexRadialFalloff, fmt.Sprintf("radial falloff `exponent` (%g..%g)", mediatexsandstone.MinTexRadialFalloff, mediatexsandstone.MaxTexRadialFalloff))
	fs.Float64Var(&radius, "radius", mediatexsandstone.DefaultTexRadialRadius, fmt.Sprintf("ring or halo peak `radius` in normalized [0, 1] (%g..%g)", mediatexsandstone.MinTexRadialRadius, mediatexsandstone.MaxTexRadialRadius))
	fs.Float64Var(&thickness, "thickness", mediatexsandstone.DefaultTexRadialThickness, fmt.Sprintf("ring or halo radial `thickness` (%g..%g)", mediatexsandstone.MinTexRadialThickness, mediatexsandstone.MaxTexRadialThickness))
	fs.IntVar(&rays, "rays", mediatexsandstone.DefaultTexRadialRays, fmt.Sprintf("ray or arm `count` for starburst, vortex, and halo (%d..%d)", mediatexsandstone.MinTexRadialRays, mediatexsandstone.MaxTexRadialRays))
	fs.Float64Var(&twist, "twist", mediatexsandstone.DefaultTexRadialTwist, fmt.Sprintf("spiral `twist` factor for vortex (%g..%g)", mediatexsandstone.MinTexRadialTwist, mediatexsandstone.MaxTexRadialTwist))
	fs.Float64Var(&noise, "noise", mediatexsandstone.DefaultTexRadialNoise, fmt.Sprintf("organic angular/radial `noise` modulation (%g..%g)", mediatexsandstone.MinTexRadialNoise, mediatexsandstone.MaxTexRadialNoise))
	fs.StringVar(&innerColor, "inner", mediatexsandstone.DefaultTexRadialInnerColor, "hot core `#RRGGBB` hex color")
	fs.StringVar(&outerColor, "outer", mediatexsandstone.DefaultTexRadialOuterColor, "outer glow tint `#RRGGBB` hex color")
	fs.BoolVar(&alpha, "alpha", mediatexsandstone.DefaultTexRadialAlpha, "write intensity to alpha channel (false outputs additive RGB on opaque black)")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexRadialSeed, "deterministic RNG `seed` for noise modulation")
	fs.StringVar(&out, "o", "", "output radial VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex radial takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex radial requires -o <output.png>")
		}

		shape, err := mediatexsandstone.ParseTexRadialShape(shapeStr)
		if err != nil {
			return clikit.Usagef("-shape: %v", err)
		}
		if err := tradCheckIntRange("width", width, mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim); err != nil {
			return err
		}
		if err := tradCheckIntRange("height", height, mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim); err != nil {
			return err
		}
		if err := tradCheckFloatRange("falloff", falloff, mediatexsandstone.MinTexRadialFalloff, mediatexsandstone.MaxTexRadialFalloff); err != nil {
			return err
		}
		if err := tradCheckFloatRange("radius", radius, mediatexsandstone.MinTexRadialRadius, mediatexsandstone.MaxTexRadialRadius); err != nil {
			return err
		}
		if err := tradCheckFloatRange("thickness", thickness, mediatexsandstone.MinTexRadialThickness, mediatexsandstone.MaxTexRadialThickness); err != nil {
			return err
		}
		if err := tradCheckIntRange("rays", rays, mediatexsandstone.MinTexRadialRays, mediatexsandstone.MaxTexRadialRays); err != nil {
			return err
		}
		if err := tradCheckFloatRange("twist", twist, mediatexsandstone.MinTexRadialTwist, mediatexsandstone.MaxTexRadialTwist); err != nil {
			return err
		}
		if err := tradCheckFloatRange("noise", noise, mediatexsandstone.MinTexRadialNoise, mediatexsandstone.MaxTexRadialNoise); err != nil {
			return err
		}

		opts := mediatexsandstone.TexRadialOptions{
			Width:      width,
			Height:     height,
			Shape:      shape,
			Falloff:    falloff,
			Radius:     radius,
			Thickness:  thickness,
			Rays:       rays,
			Twist:      twist,
			Noise:      noise,
			InnerColor: innerColor,
			OuterColor: outerColor,
			Alpha:      alpha,
			Seed:       seed,
		}

		report, err := mediatexsandstone.GenerateTexRadialFile(out, opts)
		if err != nil {
			return err
		}

		doc := tradResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texradial"},
			TexRadialReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, shape=%s, alpha=%t, mean=%.4f, peak=%.4f, borderMaxAlpha=%.4f)\n",
				report.Output, report.Width, report.Height, report.Shape, report.Alpha,
				report.MeanIntensity, report.PeakIntensity, report.BorderMaxAlpha)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tradCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tradCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
