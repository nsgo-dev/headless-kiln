package texbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexbevelCommand = &clikit.Command{
	Name:    "texbevel",
	Args:    "<input-image>",
	Summary: "Generate beveled height, tangent-space normal and directional-lit embossed maps from an icon or decal mask",
	Define:  clikit.OneInput(tbvlDefine),
}

type tbvlResult struct {
	clikit.Result
	mediatexpack.TexBevelReport
}

func tbvlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		profileStr     string
		width          float64
		sourceStr      string
		cutoff         float64
		strength       float64
		directX        bool
		lightAngle     float64
		lightElevation float64
		out            string
		normalOut      string
		heightOut      string
		asJSON         bool
	)
	fs.StringVar(&profileStr, "profile", string(mediatexpack.TexBevelSmooth), "bevel `profile` (linear, smooth, round or chisel)")
	fs.Float64Var(&width, "width", 8.0, "bevel inset width in `pixels` (1..128)")
	fs.StringVar(&sourceStr, "source", "alpha", "mask channel `source` (alpha or luma)")
	fs.Float64Var(&cutoff, "cutoff", 0.5, "foreground mask `threshold` (0..1)")
	fs.Float64Var(&strength, "strength", 6.0, "normal gradient `strength` multiplier (0.1..32)")
	fs.BoolVar(&directX, "directx", false, "flip normal green channel for DirectX (-Y)")
	fs.Float64Var(&lightAngle, "light-angle", 315.0, "directional light azimuth in `degrees` for embossed output (0=top, 315=top-left)")
	fs.Float64Var(&lightElevation, "light-elevation", 45.0, "directional light elevation in `degrees` (5..85)")
	fs.StringVar(&out, "o", "", "output directional-lit embossed RGBA PNG or JPEG `file`")
	fs.StringVar(&normalOut, "normal-out", "", "output tangent-space normal map PNG `file`")
	fs.StringVar(&heightOut, "height-out", "", "output beveled grayscale heightmap PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texbevel takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" && strings.TrimSpace(normalOut) == "" && strings.TrimSpace(heightOut) == "" {
			return clikit.Usagef("texbevel needs at least one of -o, -normal-out or -height-out")
		}
		profile, err := mediatexpack.ParseTexBevelProfile(profileStr)
		if err != nil {
			return clikit.Usagef("-profile: %v", err)
		}
		source, err := mediatexpack.ParseTexBevelSource(sourceStr)
		if err != nil {
			return clikit.Usagef("-source: %v", err)
		}
		if err := tbvlCheckFlagRange("width", width, 1.0, 128.0); err != nil {
			return err
		}
		if err := tbvlCheckFlagRange("cutoff", cutoff, 0.0, 1.0); err != nil {
			return err
		}
		if err := tbvlCheckFlagRange("strength", strength, 0.1, 32.0); err != nil {
			return err
		}
		if err := tbvlCheckFinite("light-angle", lightAngle); err != nil {
			return err
		}
		if err := tbvlCheckFlagRange("light-elevation", lightElevation, 5.0, 85.0); err != nil {
			return err
		}

		opts := mediatexpack.DefaultTexBevelOptions()
		opts.Profile = profile
		opts.Width = width
		opts.Source = source
		opts.Cutoff = cutoff
		opts.Strength = strength
		opts.DirectX = directX
		opts.LightAzimuthDeg = lightAngle
		opts.LightElevationDeg = lightElevation

		report, err := mediatexpack.GenerateTextureBevelFile(args[0], out, normalOut, heightOut, opts)
		if err != nil {
			return err
		}

		doc := tbvlResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texbevel"},
			TexBevelReport: report,
		}
		if !asJSON {
			var outs []string
			if report.Output != "" {
				outs = append(outs, report.Output)
			}
			if report.NormalOut != "" {
				outs = append(outs, report.NormalOut)
			}
			if report.HeightOut != "" {
				outs = append(outs, report.HeightOut)
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, profile=%s, width=%.2f, fg=%d, meanHeight=%.3f)\n",
				strings.Join(outs, ", "), report.ImgWidth, report.ImgHeight, report.Profile, report.Width,
				report.ForegroundPixels, report.MeanHeight)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbvlCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbvlCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
