package texg

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
)

var TexgradientCommand = &clikit.Command{
	Name:    "texgradient",
	Summary: "Generate gradient and multi-stop color ramp textures: linear, radial, angular, diamond and more as smooth fields, engine lookup ramps with -lut, or a two-color checker or grid",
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
		width        int
		height       int
		lut          bool
		ramp         tgradRamp
		out          string
		asJSON       bool
	)

	fs.StringVar(&typeStr, "type", string(mediatexheight2normal.DefaultTexGradientType), "gradient `type` ("+strings.Join(tgradTypes(), ", ")+"): radial, quadratic-radial and diamond start with the first stop at the center, angular sweeps around it from +X; checker and grid draw the first and last stop")
	fs.StringVar(&stops, "stops", mediatexheight2normal.DefaultTexGradientStops, "comma-separated #RRGGBB or #RRGGBBAA color `stops`, each with an optional position 0..1 as #RRGGBB:pos or pos:#RRGGBB")
	fs.BoolVar(&dither, "dither", false, "apply ordered 4x4 Bayer dithering to reduce 8-bit banding")
	fs.Float64Var(&angle, "angle", mediatexheight2normal.DefaultTexGradientAngle, "rotation `degrees` around the gradient center, clockwise; with -lut, of linear and angular alone")
	fs.Float64Var(&centerX, "center-x", mediatexheight2normal.DefaultTexGradientCenterX, fmt.Sprintf("normalized center `x` coordinate (%g..%g)", mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter))
	fs.Float64Var(&centerY, "center-y", mediatexheight2normal.DefaultTexGradientCenterY, fmt.Sprintf("normalized center `y` coordinate (%g..%g)", mediatexheight2normal.MinTexGradientCenter, mediatexheight2normal.MaxTexGradientCenter))
	fs.Float64Var(&scale, "scale", mediatexheight2normal.DefaultTexGradientScale, fmt.Sprintf("gradient coordinate `scale` (%g..%g)", mediatexheight2normal.MinTexGradientScale, mediatexheight2normal.MaxTexGradientScale))
	fs.StringVar(&repeatStr, "repeat", string(mediatexheight2normal.DefaultTexGradientRepeat), "coordinate wrap `mode` ("+strings.Join(mediatexheight2normal.ListTexGradientRepeatModes(), ", ")+")")
	fs.BoolVar(&invert, "invert", false, "run from the last stop to the first, such as a glow that is brightest at the center")
	fs.BoolVar(&alphaFromFac, "alpha-from-fac", false, "write gradient factor into the alpha channel for transparent particle masks")
	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGradientSize, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGradientSize, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim)
	fs.BoolVar(&lut, "lut", false, "write a lookup ramp for an engine (-type linear, radial, angular or diamond): the first and last texels are exactly the end stops, and the stored sRGB values are mixed, not linear light")
	ramp.define(fs)
	fs.StringVar(&out, "o", "", "output gradient PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex gradient takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex gradient requires -o <output.png>")
		}
		kind := strings.ToLower(strings.TrimSpace(typeStr))
		if instead := map[string]string{"spherical": "radial -invert", "quadratic-sphere": "quadratic-radial -invert"}[kind]; instead != "" {
			return clikit.Usagef("-type %s is -type %s now", kind, instead)
		}
		if !slices.Contains(tgradTypes(), kind) {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(tgradTypes(), ", "), typeStr)
		}
		if err := tgradCheckFlags(fs, kind, lut); err != nil {
			return err
		}
		repeatMode, err := mediatexheight2normal.ParseTexGradientRepeat(repeatStr)
		if err != nil {
			return clikit.Usagef("-repeat: %v", err)
		}

		if err := tgradCheckIntRange("width", width, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim); err != nil {
			return err
		}
		if err := tgradCheckIntRange("height", height, mediatexheight2normal.MinTexGradientDim, mediatexheight2normal.MaxTexGradientDim); err != nil {
			return err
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

		if lut || slices.Contains(tgradPatterns, kind) {
			return ramp.run(a, out, asJSON, kind, stops, width, height, angle)
		}

		stops = tgradStops(stops, false)
		if err := mediatexheight2normal.CheckTexGradientStops(stops); strings.TrimSpace(stops) != "" && err != nil {
			return clikit.Usagef("-stops: %v", err)
		}

		opts := mediatexheight2normal.TexGradientOptions{
			Type:         mediatexheight2normal.TexGradientType(kind),
			Repeat:       repeatMode,
			Width:        width,
			Height:       height,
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
