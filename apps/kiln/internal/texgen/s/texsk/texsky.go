package texsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexskyCommand = &clikit.Command{
	Name:    "texsky",
	Summary: "Synthesize seamless 360-degree equirectangular skybox dome textures with Rayleigh/Mie scattering, sun, clouds, stars, and aurora",
	Define:  tskyDefine,
}

type tskyResult struct {
	clikit.Result
	mediatexspecaa.TexSkyReport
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

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSkyWidth, fmt.Sprintf("output skybox `width` in pixels (%d..%d)", mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSkyHeight, fmt.Sprintf("output skybox `height` in pixels (%d..%d)", mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim)
	fs.StringVar(&presetStr, "preset", string(mediatexspecaa.DefaultTexSkyPreset), "sky dome `preset` ("+strings.Join(mediatexspecaa.ListTexSkyPresets(), ", ")+")")
	fs.Float64Var(&sunElevation, "sun-elevation", 0, fmt.Sprintf("sun elevation `degrees` (%g..%g; defaults per preset)", mediatexspecaa.MinTexSkySunElevation, mediatexspecaa.MaxTexSkySunElevation))
	fs.Float64Var(&sunAzimuth, "sun-azimuth", mediatexspecaa.DefaultTexSkySunAzimuth, fmt.Sprintf("sun compass heading `degrees` (%g..%g)", mediatexspecaa.MinTexSkySunAzimuth, mediatexspecaa.MaxTexSkySunAzimuth))
	fs.Float64Var(&clouds, "clouds", mediatexspecaa.DefaultTexSkyClouds, fmt.Sprintf("upper-hemisphere cloud cover `fraction` (%g..%g)", mediatexspecaa.MinTexSkyClouds, mediatexspecaa.MaxTexSkyClouds))
	fs.Float64Var(&stars, "stars", mediatexspecaa.DefaultTexSkyStars, fmt.Sprintf("starfield `density` (%g..%g, or -1 for preset default)", mediatexspecaa.MinTexSkyStars, mediatexspecaa.MaxTexSkyStars))
	fs.Float64Var(&turbidity, "turbidity", mediatexspecaa.DefaultTexSkyTurbidity, fmt.Sprintf("atmospheric Mie haze `turbidity` (%g..%g)", mediatexspecaa.MinTexSkyTurbidity, mediatexspecaa.MaxTexSkyTurbidity))
	fs.StringVar(&groundColor, "ground", "", "lower-hemisphere ground bounce `#RRGGBB` hex color (defaults to preset)")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSkySeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output equirectangular skybox PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex sky takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex sky requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		preset, err := mediatexspecaa.ParseTexSkyPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tskyCheckIntRange("width", width, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim); err != nil {
			return err
		}
		if err := tskyCheckIntRange("height", height, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim); err != nil {
			return err
		}
		if set["sun-elevation"] {
			if err := tskyCheckFloatRange("sun-elevation", sunElevation, mediatexspecaa.MinTexSkySunElevation, mediatexspecaa.MaxTexSkySunElevation); err != nil {
				return err
			}
		}
		if err := tskyCheckFloatRange("sun-azimuth", sunAzimuth, mediatexspecaa.MinTexSkySunAzimuth, mediatexspecaa.MaxTexSkySunAzimuth); err != nil {
			return err
		}
		if set["clouds"] {
			if err := tskyCheckFloatRange("clouds", clouds, mediatexspecaa.MinTexSkyClouds, mediatexspecaa.MaxTexSkyClouds); err != nil {
				return err
			}
		}
		if set["stars"] {
			if math.IsNaN(stars) || math.IsInf(stars, 0) || (stars != mediatexspecaa.DefaultTexSkyStars && (stars < mediatexspecaa.MinTexSkyStars || stars > mediatexspecaa.MaxTexSkyStars)) {
				return clikit.Usagef("-stars must be between %g and %g (or -1 for preset default), got %v", mediatexspecaa.MinTexSkyStars, mediatexspecaa.MaxTexSkyStars, stars)
			}
		}
		if err := tskyCheckFloatRange("turbidity", turbidity, mediatexspecaa.MinTexSkyTurbidity, mediatexspecaa.MaxTexSkyTurbidity); err != nil {
			return err
		}

		opts := mediatexspecaa.TexSkyOptions{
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

		report, err := mediatexspecaa.GenerateTexSkyFile(out, opts)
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
