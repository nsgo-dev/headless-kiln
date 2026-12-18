package texsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexskyCommand = &clikit.Command{
	Name:    "texsky",
	Summary: "Synthesize seamless 360-degree equirectangular skybox dome textures with Rayleigh/Mie scattering, sun, clouds, stars, and aurora",
	Define:  tskyDefine,
}

type tskyResult struct {
	clikit.Result
	media.TexSkyReport
}

func tskyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		presetStr    string
		sunElevation float64
		sunAzimuth   float64
		clouds       float64
		stars        float64
		turbidity    float64
		groundColor  string
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", media.DefaultTexSkyWidth, fmt.Sprintf("output skybox `width` in pixels (%d..%d)", media.MinTexSkyDim, media.MaxTexSkyDim))
	fs.IntVar(&height, "height", media.DefaultTexSkyHeight, fmt.Sprintf("output skybox `height` in pixels (%d..%d)", media.MinTexSkyDim, media.MaxTexSkyDim))
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexSkyPreset), "sky dome `preset` ("+strings.Join(media.ListTexSkyPresets(), ", ")+")")
	fs.Float64Var(&sunElevation, "sun-elevation", 0, fmt.Sprintf("sun elevation `degrees` (%g..%g; defaults per preset)", media.MinTexSkySunElevation, media.MaxTexSkySunElevation))
	fs.Float64Var(&sunAzimuth, "sun-azimuth", media.DefaultTexSkySunAzimuth, fmt.Sprintf("sun compass heading `degrees` (%g..%g)", media.MinTexSkySunAzimuth, media.MaxTexSkySunAzimuth))
	fs.Float64Var(&clouds, "clouds", media.DefaultTexSkyClouds, fmt.Sprintf("upper-hemisphere cloud cover `fraction` (%g..%g)", media.MinTexSkyClouds, media.MaxTexSkyClouds))
	fs.Float64Var(&stars, "stars", media.DefaultTexSkyStars, fmt.Sprintf("starfield `density` (%g..%g, or -1 for preset default)", media.MinTexSkyStars, media.MaxTexSkyStars))
	fs.Float64Var(&turbidity, "turbidity", media.DefaultTexSkyTurbidity, fmt.Sprintf("atmospheric Mie haze `turbidity` (%g..%g)", media.MinTexSkyTurbidity, media.MaxTexSkyTurbidity))
	fs.StringVar(&groundColor, "ground", "", "lower-hemisphere ground bounce `#RRGGBB` hex color (defaults to preset)")
	fs.Int64Var(&seed, "seed", media.DefaultTexSkySeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output equirectangular skybox PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texsky takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texsky requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		preset, err := media.ParseTexSkyPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tskyCheckIntRange("width", width, media.MinTexSkyDim, media.MaxTexSkyDim); err != nil {
			return err
		}
		if err := tskyCheckIntRange("height", height, media.MinTexSkyDim, media.MaxTexSkyDim); err != nil {
			return err
		}
		if set["sun-elevation"] {
			if err := tskyCheckFloatRange("sun-elevation", sunElevation, media.MinTexSkySunElevation, media.MaxTexSkySunElevation); err != nil {
				return err
			}
		}
		if err := tskyCheckFloatRange("sun-azimuth", sunAzimuth, media.MinTexSkySunAzimuth, media.MaxTexSkySunAzimuth); err != nil {
			return err
		}
		if set["clouds"] {
			if err := tskyCheckFloatRange("clouds", clouds, media.MinTexSkyClouds, media.MaxTexSkyClouds); err != nil {
				return err
			}
		}
		if set["stars"] {
			if math.IsNaN(stars) || math.IsInf(stars, 0) || (stars != media.DefaultTexSkyStars && (stars < media.MinTexSkyStars || stars > media.MaxTexSkyStars)) {
				return clikit.Usagef("-stars must be between %g and %g (or -1 for preset default), got %v", media.MinTexSkyStars, media.MaxTexSkyStars, stars)
			}
		}
		if err := tskyCheckFloatRange("turbidity", turbidity, media.MinTexSkyTurbidity, media.MaxTexSkyTurbidity); err != nil {
			return err
		}

		opts := media.TexSkyOptions{
			Width:           width,
			Height:          height,
			Preset:          preset,
			SunElevation:    sunElevation,
			SunElevationSet: set["sun-elevation"],
			SunAzimuth:      sunAzimuth,
			SunAzimuthSet:   true,
			CloudsSet:       set["clouds"],
			Stars:           stars,
			StarsSet:        set["stars"],
			Turbidity:       turbidity,
			GroundColor:     groundColor,
			Seed:            seed,
		}
		if set["clouds"] {
			opts.Clouds = clouds
		}

		report, err := media.GenerateTexSkyFile(out, opts)
		if err != nil {
			return err
		}

		doc := tskyResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texsky"},
			TexSkyReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, sunEl=%.1f, sunAz=%.1f, clouds=%.2f, zenithLuma=%.4f, horizonLuma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Preset, report.SunElevation, report.SunAzimuth,
				report.Clouds, report.MeanZenithLuma, report.MeanHorizonLuma, report.HorizontalSeamDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tskyCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tskyCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
