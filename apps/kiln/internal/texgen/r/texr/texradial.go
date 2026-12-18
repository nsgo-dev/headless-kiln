package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexradialCommand = &clikit.Command{
	Name:    "texradial",
	Summary: "Synthesize procedural radial particle, shockwave ring, starburst flare, vortex, and magic halo VFX sprites",
	Define:  tradDefine,
}

type tradResult struct {
	clikit.Result
	media.TexRadialReport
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

	fs.IntVar(&width, "width", media.DefaultTexRadialWidth, fmt.Sprintf("output sprite `width` in pixels (%d..%d)", media.MinTexRadialDim, media.MaxTexRadialDim))
	fs.IntVar(&height, "height", media.DefaultTexRadialHeight, fmt.Sprintf("output sprite `height` in pixels (%d..%d)", media.MinTexRadialDim, media.MaxTexRadialDim))
	fs.StringVar(&shapeStr, "shape", string(media.DefaultTexRadialShape), "radial VFX `shape` ("+strings.Join(media.ListTexRadialShapes(), ", ")+")")
	fs.Float64Var(&falloff, "falloff", media.DefaultTexRadialFalloff, fmt.Sprintf("radial falloff `exponent` (%g..%g)", media.MinTexRadialFalloff, media.MaxTexRadialFalloff))
	fs.Float64Var(&radius, "radius", media.DefaultTexRadialRadius, fmt.Sprintf("ring or halo peak `radius` in normalized [0, 1] (%g..%g)", media.MinTexRadialRadius, media.MaxTexRadialRadius))
	fs.Float64Var(&thickness, "thickness", media.DefaultTexRadialThickness, fmt.Sprintf("ring or halo radial `thickness` (%g..%g)", media.MinTexRadialThickness, media.MaxTexRadialThickness))
	fs.IntVar(&rays, "rays", media.DefaultTexRadialRays, fmt.Sprintf("ray or arm `count` for starburst, vortex, and halo (%d..%d)", media.MinTexRadialRays, media.MaxTexRadialRays))
	fs.Float64Var(&twist, "twist", media.DefaultTexRadialTwist, fmt.Sprintf("spiral `twist` factor for vortex (%g..%g)", media.MinTexRadialTwist, media.MaxTexRadialTwist))
	fs.Float64Var(&noise, "noise", media.DefaultTexRadialNoise, fmt.Sprintf("organic angular/radial `noise` modulation (%g..%g)", media.MinTexRadialNoise, media.MaxTexRadialNoise))
	fs.StringVar(&innerColor, "inner", media.DefaultTexRadialInnerColor, "hot core `#RRGGBB` hex color")
	fs.StringVar(&outerColor, "outer", media.DefaultTexRadialOuterColor, "outer glow tint `#RRGGBB` hex color")
	fs.BoolVar(&alpha, "alpha", media.DefaultTexRadialAlpha, "write intensity to alpha channel (false outputs additive RGB on opaque black)")
	fs.Int64Var(&seed, "seed", media.DefaultTexRadialSeed, "deterministic RNG `seed` for noise modulation")
	fs.StringVar(&out, "o", "", "output radial VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texradial takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texradial requires -o <output.png>")
		}

		shape, err := media.ParseTexRadialShape(shapeStr)
		if err != nil {
			return clikit.Usagef("-shape: %v", err)
		}
		if err := tradCheckIntRange("width", width, media.MinTexRadialDim, media.MaxTexRadialDim); err != nil {
			return err
		}
		if err := tradCheckIntRange("height", height, media.MinTexRadialDim, media.MaxTexRadialDim); err != nil {
			return err
		}
		if err := tradCheckFloatRange("falloff", falloff, media.MinTexRadialFalloff, media.MaxTexRadialFalloff); err != nil {
			return err
		}
		if err := tradCheckFloatRange("radius", radius, media.MinTexRadialRadius, media.MaxTexRadialRadius); err != nil {
			return err
		}
		if err := tradCheckFloatRange("thickness", thickness, media.MinTexRadialThickness, media.MaxTexRadialThickness); err != nil {
			return err
		}
		if err := tradCheckIntRange("rays", rays, media.MinTexRadialRays, media.MaxTexRadialRays); err != nil {
			return err
		}
		if err := tradCheckFloatRange("twist", twist, media.MinTexRadialTwist, media.MaxTexRadialTwist); err != nil {
			return err
		}
		if err := tradCheckFloatRange("noise", noise, media.MinTexRadialNoise, media.MaxTexRadialNoise); err != nil {
			return err
		}

		opts := media.TexRadialOptions{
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

		report, err := media.GenerateTexRadialFile(out, opts)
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
