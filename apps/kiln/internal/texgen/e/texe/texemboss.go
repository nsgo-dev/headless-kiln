package texe

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexembossCommand = &clikit.Command{
	Name:    "texemboss",
	Args:    "<input-image>",
	Summary: "Apply directional emboss, shaded-relief, and baked-lighting stylization to a texture",
	Define:  clikit.OneInput(tembDefine),
}

type tembResult struct {
	clikit.Result
	mediatexfoam.TexEmbossReport
}

func tembDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		angle       float64
		elevation   float64
		strength    float64
		ambient     float64
		specular    float64
		blend       string
		lightColor  string
		shadowColor string
		tile        bool
		out         string
		asJSON      bool
	)
	fs.Float64Var(&angle, "light-angle", 315.0, "directional light azimuth in `degrees`, clockwise from the top as on texbevel (0=top, 90=right, 315=top-left)")
	fs.Float64Var(&elevation, "light-elevation", 45.0, "directional light elevation in `degrees` (5..89)")
	fs.Float64Var(&strength, "strength", 2.0, "relief normal gradient `strength` multiplier (>0)")
	fs.Float64Var(&ambient, "ambient", 0.35, "ambient fill light `level` (0..1)")
	fs.Float64Var(&specular, "specular", 0.0, "Blinn-Phong specular highlight `intensity` (0..1)")
	fs.StringVar(&blend, "blend", mediatexfoam.TexEmbossBlendReplace, "relief blend `mode`: replace (shaded relief), overlay (albedo relief pop), or multiply")
	fs.StringVar(&lightColor, "light-color", "#ffffff", "highlight tint `#RRGGBB` or #RGB hex color")
	fs.StringVar(&shadowColor, "shadow-color", "#000000", "shadow tint `#RRGGBB` or #RGB hex color")
	fs.BoolVar(&tile, "wrap", true, "enable periodic toroidal wrapping for seamless tileable textures")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texemboss takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texemboss needs -o for the output file")
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-light-angle must be finite, got %v", angle)
		}
		if err := tembCheckFlagRange("light-elevation", elevation, 5.0, 89.0); err != nil {
			return err
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
			return clikit.Usagef("-strength must be greater than 0, got %v", strength)
		}
		if err := tembCheckFlagRange("ambient", ambient, 0.0, 1.0); err != nil {
			return err
		}
		if err := tembCheckFlagRange("specular", specular, 0.0, 1.0); err != nil {
			return err
		}

		blendMode := strings.ToLower(strings.TrimSpace(blend))
		switch blendMode {
		case mediatexfoam.TexEmbossBlendReplace, mediatexfoam.TexEmbossBlendOverlay, mediatexfoam.TexEmbossBlendMultiply:
		default:
			return clikit.Usagef("-blend must be %q, %q, or %q, got %q",
				mediatexfoam.TexEmbossBlendReplace, mediatexfoam.TexEmbossBlendOverlay, mediatexfoam.TexEmbossBlendMultiply, blend)
		}

		if err := tembValidateHexColor("light-color", lightColor); err != nil {
			return err
		}
		if err := tembValidateHexColor("shadow-color", shadowColor); err != nil {
			return err
		}

		opts := mediatexfoam.DefaultTexEmbossOptions()
		opts.Angle = angle
		opts.Elevation = elevation
		opts.Strength = strength
		opts.Ambient = ambient
		opts.Specular = specular
		opts.Blend = blendMode
		opts.LightColor = lightColor
		opts.ShadowColor = shadowColor
		opts.Tileable = tile

		report, err := mediatexfoam.EmbossTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tembResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texemboss"},
			TexEmbossReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, angle=%.1f, elevation=%.1f, strength=%.2f, blend=%s, tile=%t, shade=[%.3f..%.3f], mean=%.3f)\n",
				report.Output, report.Width, report.Height,
				report.Angle, report.Elevation, report.Strength,
				report.Blend, report.Tileable,
				report.MinShade, report.MaxShade, report.MeanShade)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tembCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tembValidateHexColor(name, raw string) error {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return clikit.Usagef("-%s must be #RRGGBB or #RGB hex, got %q", name, raw)
	}
	if _, err := strconv.ParseUint(s, 16, 32); err != nil {
		return clikit.Usagef("-%s must be #RRGGBB or #RGB hex, got %q", name, raw)
	}
	return nil
}
