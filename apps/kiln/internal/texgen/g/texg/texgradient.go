package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgradientCommand = &clikit.Command{
	Name:    "texgradient",
	Summary: "Generate procedural gradient and multi-stop color ramp textures modeled after Blender's Gradient Texture node",
	Define:  tgradDefine,
}

type tgradResult struct {
	clikit.Result
	mediatexheight2normal.TexGradientReport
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

	fs.StringVar(&typeStr, "type", string(mediatexheight2normal.DefaultTexGradientType), "gradient `type` ("+strings.Join(mediatexheight2normal.ListTexGradientTypes(), ", ")+")")
	fs.StringVar(&stops, "stops", mediatexheight2normal.DefaultTexGradientStops, "comma-separated #RRGGBB, #RRGGBBAA, or pos:#RRGGBB color ramp `stops`")
	fs.BoolVar(&dither, "dither", false, "apply ordered 4x4 Bayer dithering to reduce 8-bit banding")
	fs.Float64Var(&angle, "angle", mediatexheight2normal.DefaultTexGradientAngle, "rotation `degrees` around gradient center")
	fs.Float64Var(&centerX, "center-x", mediatexheight2normal.DefaultTexGradientCenterX, fmt.Sprintf("normalized center `x` coordinate (%g..%g)", mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter))
	fs.Float64Var(&centerY, "center-y", mediatexheight2normal.DefaultTexGradientCenterY, fmt.Sprintf("normalized center `y` coordinate (%g..%g)", mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter))
	fs.Float64Var(&scale, "scale", mediatexheight2normal.DefaultTexGradientScale, fmt.Sprintf("gradient coordinate `scale` (%g..%g)", mediatexheight2normal.MinTexGradientScale, mediatexheight2normal.MaxTexGradientScale))
	fs.StringVar(&repeatStr, "repeat", string(mediatexheight2normal.DefaultTexGradientRepeat), "coordinate wrap `mode` ("+strings.Join(mediatexheight2normal.ListTexGradientRepeatModes(), ", ")+")")
	fs.BoolVar(&invert, "invert", false, "invert gradient factor (1 - fac)")
	fs.BoolVar(&alphaFromFac, "alpha-from-fac", false, "write gradient factor into the alpha channel for transparent particle masks")
	fs.IntVar(&size, "size", mediatexheight2normal.DefaultTexGradientSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim))
	fs.StringVar(&out, "o", "", "output gradient PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex gradient takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex gradient requires -o <output.png>")
		}
		gradType, err := mediatexheight2normal.ParseTexGradientType(typeStr)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}
		repeatMode, err := mediatexheight2normal.ParseTexGradientRepeat(repeatStr)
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
		if err := tgradCheckIntRange("size", size, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tgradCheckIntRange("width", width, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tgradCheckIntRange("height", height, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim); err != nil {
				return err
			}
			h = height
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tgradCheckFloatRange("center-x", centerX, mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter); err != nil {
			return err
		}
		if err := tgradCheckFloatRange("center-y", centerY, mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter); err != nil {
			return err
		}
		if err := tgradCheckFloatRange("scale", scale, mediatexheight2normal.MinTexGradientScale, mediatexheight2normal.MaxTexGradientScale); err != nil {
			return err
		}

		opts := mediatexheight2normal.TexGradientOptions{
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

		report, err := mediatexheight2normal.GenerateTexGradientFile(out, opts)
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
