package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexgradientCommand = &clikit.Command{
	Name:    "texgradient",
	Summary: "Generate procedural gradient and multi-stop color ramp textures modeled after Blender's Gradient Texture node",
	Define:  tgradDefine,
}

type tgradResult struct {
	clikit.Result
	media.TexGradientReport
}

func tgradDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		typeStr      string
		repeatStr    string
		stops        string
		angle        float64
		centerX      float64
		centerY      float64
		scale        float64
		dither       bool
		invert       bool
		alphaFromFac bool
		size         int
		width        int
		height       int
		out          string
		asJSON       bool
	)

	fs.StringVar(&typeStr, "type", string(media.DefaultTexGradientType), "gradient `type` ("+strings.Join(media.ListTexGradientTypes(), ", ")+")")
	fs.StringVar(&stops, "stops", media.DefaultTexGradientStops, "comma-separated `#RRGGBB`, `#RRGGBBAA`, or `pos:#RRGGBB` color ramp stops")
	fs.BoolVar(&dither, "dither", false, "apply ordered 4x4 Bayer dithering to reduce 8-bit banding")
	fs.Float64Var(&angle, "angle", media.DefaultTexGradientAngle, "rotation `degrees` around gradient center")
	fs.Float64Var(&centerX, "center-x", media.DefaultTexGradientCenterX, fmt.Sprintf("normalized center `x` coordinate (%g..%g)", media.MinTexGradientCenter, media.MaxTexGradientCenter))
	fs.Float64Var(&centerY, "center-y", media.DefaultTexGradientCenterY, fmt.Sprintf("normalized center `y` coordinate (%g..%g)", media.MinTexGradientCenter, media.MaxTexGradientCenter))
	fs.Float64Var(&scale, "scale", media.DefaultTexGradientScale, fmt.Sprintf("gradient coordinate `scale` (%g..%g)", media.MinTexGradientScale, media.MaxTexGradientScale))
	fs.StringVar(&repeatStr, "repeat", string(media.DefaultTexGradientRepeat), "coordinate wrap `mode` ("+strings.Join(media.ListTexGradientRepeatModes(), ", ")+")")
	fs.BoolVar(&invert, "invert", false, "invert gradient factor (1 - fac)")
	fs.BoolVar(&alphaFromFac, "alpha-from-fac", false, "write gradient factor into the alpha channel for transparent particle masks")
	fs.IntVar(&size, "size", media.DefaultTexGradientSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", media.MinTexGradientDim, media.MaxTexGradientDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", media.MinTexGradientDim, media.MaxTexGradientDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", media.MinTexGradientDim, media.MaxTexGradientDim))
	fs.StringVar(&out, "o", "", "output gradient PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texgradient takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texgradient requires -o <output.png>")
		}
		gradType, err := media.ParseTexGradientType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		repeatMode, err := media.ParseTexGradientRepeat(repeatStr)
		if err != nil {
			return clikit.Usagef("-repeat: %v", err)
		}

		widthSet, heightSet := false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})
		if err := tgradCheckIntRange("size", size, media.MinTexGradientDim, media.MaxTexGradientDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tgradCheckIntRange("width", width, media.MinTexGradientDim, media.MaxTexGradientDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tgradCheckIntRange("height", height, media.MinTexGradientDim, media.MaxTexGradientDim); err != nil {
				return err
			}
			h = height
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tgradCheckFloatRange("center-x", centerX, media.MinTexGradientCenter, media.MaxTexGradientCenter); err != nil {
			return err
		}
		if err := tgradCheckFloatRange("center-y", centerY, media.MinTexGradientCenter, media.MaxTexGradientCenter); err != nil {
			return err
		}
		if err := tgradCheckFloatRange("scale", scale, media.MinTexGradientScale, media.MaxTexGradientScale); err != nil {
			return err
		}

		opts := media.TexGradientOptions{
			Type:         gradType,
			Repeat:       repeatMode,
			Width:        w,
			Height:       h,
			Stops:        stops,
			Angle:        angle,
			CenterX:      centerX,
			CenterY:      centerY,
			Scale:        scale,
			Dither:       dither,
			Invert:       invert,
			AlphaFromFac: alphaFromFac,
		}

		report, err := media.GenerateTexGradientFile(out, opts)
		if err != nil {
			return err
		}

		doc := tgradResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "texgradient"},
			TexGradientReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, type=%s, repeat=%s, stops=%d, luma=%.3f..%.3f, dither=%t)\n",
				report.Output, report.Width, report.Height, report.Type, report.Repeat,
				report.StopCount, report.MinLuma, report.MaxLuma, report.Dither)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgradCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgradCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
