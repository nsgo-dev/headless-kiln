package cliuv

import (
	"bytes"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
)

// skyCommand generates a Cycles-style Nishita physical atmosphere equirectangular skybox.
var SkyCommand = &cliassemble2.Command{
	Name:    "sky",
	Summary: "Compute a physical HDR sky that lights a scene, a Cycles-style Nishita atmosphere as an equirectangular .hdr, .exr or .png; for a stylised painted sky or a cubemap of one use kiln gen tex sky",
	Define:  defineSky,
}

type SkyResult struct {
	clicore.JSONResult
	File             string     `json:"file"`
	Format           string     `json:"format"`
	Width            int        `json:"width"`
	Height           int        `json:"height"`
	Preset           string     `json:"preset,omitempty"`
	PixelHash        string     `json:"pixelHash"`
	SunDirection     [3]float32 `json:"sunDirection"`
	LightDirection   [3]float32 `json:"lightDirection"`
	SunColor         [3]float32 `json:"sunColor"`
	SunIntensity     float32    `json:"sunIntensity"`
	ZenithLuminance  float32    `json:"zenithLuminance"`
	HorizonLuminance float32    `json:"horizonLuminance"`
	ZenithColor      [3]float32 `json:"zenithColor"`
	HorizonColor     [3]float32 `json:"horizonColor"`
}

func defineSky(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	def := renderpasses.DefaultNishitaOptions()
	var (
		out          string
		sz           = clicore.Size{W: 512, H: 256}
		preset       string
		sunElevation = def.SunElevationDeg
		sunAzimuth   = def.SunAzimuthDeg
		sunDisc      = def.SunDisc
		sunSize      = def.SunSizeDeg
		sunIntensity = def.SunIntensity
		airDensity   = def.AirDensity
		dustDensity  = def.DustDensity
		ozoneDensity = def.OzoneDensity
		altitude     = def.AltitudeM
		groundAlbedo string
		exposureEV   float64
		tonemap      = "aces"
		asJSON       bool
		sunAt        climesh.SunAtFlags
	)
	fs.StringVar(&out, "o", "", "output equirectangular skybox `file` (.hdr, .exr or .png; required)")
	fs.Var(&sz, "size", "output skybox size `N|WxH` (default 512x256)")
	fs.StringVar(&preset, "preset", "", "sky atmosphere `preset`: noon, golden-hour, sunset, overcast or twilight (explicit sun/atmosphere flags override)")
	fs.Float64Var(&sunElevation, "sun-elevation", def.SunElevationDeg, "sun elevation angle above the horizon in `degrees` (-5..90)")
	fs.Float64Var(&sunAzimuth, "sun-azimuth", def.SunAzimuthDeg, "sun azimuth angle in `degrees` (0..360; 0=+X, 90=+Z)")
	sunAt.Define(fs)
	fs.BoolVar(&sunDisc, "sun-disc", def.SunDisc, "render the visible solar disc with limb darkening")
	fs.Float64Var(&sunSize, "sun-size", def.SunSizeDeg, "angular diameter of the solar disc in `degrees` (default 0.545)")
	fs.Float64Var(&sunIntensity, "sun-intensity", def.SunIntensity, "direct solar disc and sun intensity `scale` (non-negative)")
	fs.Float64Var(&airDensity, "air-density", def.AirDensity, "Rayleigh air molecule density `multiplier` (0..10)")
	fs.Float64Var(&dustDensity, "dust-density", def.DustDensity, "Mie aerosol and dust density `multiplier` (0..10)")
	fs.Float64Var(&ozoneDensity, "ozone-density", def.OzoneDensity, "stratospheric ozone absorption density `multiplier` (0..10)")
	fs.Float64Var(&altitude, "altitude", def.AltitudeM, "observer altitude above sea level in `metres` (0..60000)")
	fs.StringVar(&groundAlbedo, "ground-albedo", "", "below-horizon diffuse ground bounce RGB `r,g,b` in [0,1] (default 0.18,0.16,0.14)")
	fs.Float64Var(&exposureEV, "exposure", 0, "exposure compensation in `EV` stops for .png tone-mapping")
	fs.StringVar(&tonemap, "tonemap", "aces", "tone-mapping `curve` for .png output: none, reinhard, aces, neutral, agx or falsecolor")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clicore.Usagef("sky takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clicore.Usagef("-o is required (output .hdr, .exr or .png file)")
		}
		ext := strings.ToLower(filepath.Ext(out))
		var format string
		switch ext {
		case ".hdr":
			format = rendercore.FormatHDR
		case ".exr":
			format = rendercore.FormatEXR
		case ".png":
			format = rendercore.FormatPNG
		default:
			return clicore.Usagef("-o %q must end in .hdr, .exr or .png", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		opts := renderpasses.DefaultNishitaOptions()
		normPreset := ""
		if strings.TrimSpace(preset) != "" {
			p, err := renderpasses.ParseNishitaPreset(preset)
			if err != nil {
				return clicore.Usagef("-preset: %v", err)
			}
			normPreset = p
			opts, err = renderpasses.NishitaPresetOptions(p)
			if err != nil {
				return clicore.Usagef("-preset: %v", err)
			}
		}
		if set["sun-elevation"] {
			opts.SunElevationDeg = sunElevation
		}
		if set["sun-azimuth"] {
			opts.SunAzimuthDeg = sunAzimuth
		}
		pos, placed, err := sunAt.Position(set)
		if err != nil {
			return err
		}
		if placed {
			if err := climesh.ApplySunAt(&opts, pos); err != nil {
				return clicore.Usagef("%v", err)
			}
		}
		if set["sun-disc"] {
			opts.SunDisc = sunDisc
		}
		if set["sun-size"] {
			opts.SunSizeDeg = sunSize
		}
		if set["sun-intensity"] {
			opts.SunIntensity = sunIntensity
		}
		if set["air-density"] {
			opts.AirDensity = airDensity
		}
		if set["dust-density"] {
			opts.DustDensity = dustDensity
		}
		if set["ozone-density"] {
			opts.OzoneDensity = ozoneDensity
		}
		if set["altitude"] {
			opts.AltitudeM = altitude
		}
		if strings.TrimSpace(groundAlbedo) != "" {
			rgb, err := climesh.ParseRGBTripletFlag("-ground-albedo", groundAlbedo)
			if err != nil {
				return err
			}
			opts.GroundAlbedo = rgb
		}
		if err := opts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		if math.IsNaN(exposureEV) || math.IsInf(exposureEV, 0) {
			return clicore.Usagef("-exposure must be a finite EV value, got %v", exposureEV)
		}
		if _, _, err := rendercore.ParseToneMap(tonemap); err != nil {
			return clicore.Usagef("-%v", err)
		}

		res, err := renderpasses.GenerateNishitaSky(opts, sz.W, sz.H)
		if err != nil {
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		var hash string
		switch format {
		case rendercore.FormatHDR:
			var buf bytes.Buffer
			if err := renderpasses.EncodeHDR(&buf, res.Image); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, buf.Bytes()); err != nil {
				return err
			}
			hash = renderpasses.PixelHashLinear(res.Image)
		case rendercore.FormatEXR:
			exrImg := &mediaexr.LinearImage{Width: res.Image.Width, Height: res.Image.Height, Pix: res.Image.Pix}
			if err := mediaexr.WriteEXR(out, exrImg); err != nil {
				return err
			}
			hash = renderpasses.PixelHashLinear(res.Image)
		case rendercore.FormatPNG:
			rgba, err := renderpasses.ToneMapLinearToRGBA(res.Image, exposureEV, tonemap)
			if err != nil {
				return err
			}
			if err := mediaexr.WritePNG(out, rgba); err != nil {
				return err
			}
			hash = renderanime.PixelHashImage(rgba)
		}

		doc := SkyResult{
			JSONResult:       clicore.JSONResult{Version: clicore.JsonVersion, Command: "sky"},
			File:             out,
			Format:           format,
			Width:            sz.W,
			Height:           sz.H,
			Preset:           normPreset,
			PixelHash:        hash,
			SunDirection:     res.SunDirection,
			LightDirection:   res.LightDirection,
			SunColor:         res.SunColor,
			SunIntensity:     res.SunIntensity,
			ZenithLuminance:  res.ZenithLuminance,
			HorizonLuminance: res.HorizonLuminance,
			ZenithColor:      res.ZenithColor,
			HorizonColor:     res.HorizonColor,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d %s, sun=(%.3f,%.3f,%.3f), zenith=%.3f, horizon=%.3f)\n",
				out, sz.W, sz.H, format,
				res.SunDirection[0], res.SunDirection[1], res.SunDirection[2],
				res.ZenithLuminance, res.HorizonLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
