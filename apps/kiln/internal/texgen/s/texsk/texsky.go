package texsk

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexskyCommand = &clikit.Command{
	Name:    "texsky",
	Summary: "Paint a stylised skybox as one equirectangular picture or six cubemap faces: day, sunset, night, aurora, overcast, alien, dusk, storm, starry, nebula and dungeon skies, and space in five nebula palettes, also as a flat tile; for a physical HDR sky that lights a scene use kiln sky",
	Define:  tskyDefine,
	Out:     clikit.OutByStyle,
}

// tskyResult is the -json document of gen tex sky. The fields from Width to HorizontalSeamDiff describe the equirectangular image and are absent with -layout cubemap; those from FaceSize to MetadataFile describe the folder of the cubemap and both layouts.
type tskyResult struct {
	clikit.Result
	Output             string                           `json:"output,omitempty"`
	Preset             string                           `json:"preset"`
	Layout             string                           `json:"layout"`
	Seed               int64                            `json:"seed"`
	SunElevation       float64                          `json:"sunElevation"`
	SunAzimuth         float64                          `json:"sunAzimuth"`
	SunDirection       [3]float64                       `json:"sunDirection"`
	Clouds             float64                          `json:"clouds"`
	Stars              float64                          `json:"stars"`
	ZenithColor        [3]float64                       `json:"zenithColor"`
	HorizonColor       [3]float64                       `json:"horizonColor"`
	GroundColor        [3]float64                       `json:"groundColor"`
	Width              int                              `json:"width,omitempty"`
	Height             int                              `json:"height,omitempty"`
	MeanZenithLuma     *float64                         `json:"meanZenithLuma,omitempty"`
	MeanHorizonLuma    *float64                         `json:"meanHorizonLuma,omitempty"`
	HorizontalSeamDiff *float64                         `json:"horizontalSeamDiff,omitempty"`
	FaceSize           int                              `json:"faceSize,omitempty"`
	SeamContinuity     *mediatrimsheet.SkyboxSeamReport `json:"seamContinuity,omitempty"`
	OutDir             string                           `json:"outDir,omitempty"`
	Files              map[string]string                `json:"files,omitempty"`
	MetadataFile       string                           `json:"metadataFile,omitempty"`
}

func tskyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		styleStr     string
		layoutStr    string
		faceSize     int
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
	domeStyles := mediatexspecaa.ListTexSkyPresets()
	styles := slices.Concat(domeStyles, mediatrimsheet.SkyboxPresets())

	fs.StringVar(&styleStr, "style", string(mediatexspecaa.DefaultTexSkyPreset), "sky `style` ("+strings.Join(styles, ", ")+")")
	fs.StringVar(&layoutStr, "layout", string(mediatrimsheet.SkyboxFormatEquirect), "output `layout`: equirect (one 2:1 image), cubemap (the faces px, nx, py, ny, pz and nz) or both (the faces, skybox.png and skybox.json)")
	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSkyWidth, fmt.Sprintf("`width` of the equirect layout's image in pixels (%d..%d)", mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSkyHeight, fmt.Sprintf("`height` of the equirect layout's image in pixels (%d..%d)", mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim)
	fs.IntVar(&faceSize, "face-size", mediatrimsheet.DefaultSkyboxFaceSize, fmt.Sprintf("cubemap face `pixels` (%d..%d) of the cubemap and both layouts; the image of both is twice as wide as a face and as high", mediatrimsheet.MinSkyboxFaceSize, mediatrimsheet.MaxSkyboxFaceSize))
	fs.Float64Var(&sunElevation, "sun-elevation", 0, fmt.Sprintf("sun or moon elevation `degrees` (%g..%g; defaults per style)", mediatexspecaa.MinTexSkySunElevation, mediatexspecaa.MaxTexSkySunElevation))
	fs.Float64Var(&sunAzimuth, "sun-azimuth", mediatexspecaa.DefaultTexSkySunAzimuth, "sun or moon azimuth `degrees` as in kiln sky (0=+X, the middle column of the image, 90=+Z; "+mediatrimsheet.SkyboxPresets()[0]+" and the styles after it have their own default)")
	fs.Float64Var(&clouds, "clouds", mediatexspecaa.DefaultTexSkyClouds, fmt.Sprintf("cloud, mist or nebula cover `fraction` (%g..%g; defaults per style)", mediatexspecaa.MinTexSkyClouds, mediatexspecaa.MaxTexSkyClouds))
	fs.Float64Var(&stars, "stars", mediatexspecaa.DefaultTexSkyStars, fmt.Sprintf("starfield or ember `density` (%g..%g, or -1 for style default)", mediatexspecaa.MinTexSkyStars, mediatexspecaa.MaxTexSkyStars))
	fs.Float64Var(&turbidity, "turbidity", mediatexspecaa.DefaultTexSkyTurbidity, fmt.Sprintf("atmospheric haze `turbidity` (%g..%g) of the styles %s to %s", mediatexspecaa.MinTexSkyTurbidity, mediatexspecaa.MaxTexSkyTurbidity, domeStyles[0], domeStyles[len(domeStyles)-1]))
	fs.StringVar(&groundColor, "ground", "", fmt.Sprintf("lower-hemisphere ground `#RRGGBB` hex color of the styles %s to %s (defaults to style)", domeStyles[0], domeStyles[len(domeStyles)-1]))
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSkySeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output PNG `file` of the equirect layout, or the folder of the others (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tnblNebVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex sky takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex sky requires -o <output.png>, or -o <folder> with -layout cubemap or both")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		style := strings.ToLower(strings.TrimSpace(styleStr))
		if !slices.Contains(styles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(styles, tnblNebVariant), ", "), styleStr)
		}
		dome := slices.Contains(domeStyles, style)
		layout, err := mediatrimsheet.ParseSkyboxFormat(layoutStr)
		if err != nil {
			return clikit.Usagef("-layout: %v", err)
		}
		if layout == mediatrimsheet.SkyboxFormatEquirect {
			if set["face-size"] {
				return clikit.Usagef("-face-size is for -layout cubemap and both; -layout equirect takes -size or -width and -height")
			}
			if err := clikit.CheckTextureOut(out, false); err != nil {
				return err
			}
		} else {
			for _, name := range []string{"size", "width", "height"} {
				if set[name] {
					return clikit.Usagef("-%s is for -layout equirect; -layout %s takes -face-size", name, layout)
				}
			}
			if err := clikit.CheckFolderOut(out); err != nil {
				return err
			}
			width, height = 2*faceSize, faceSize
		}
		if !dome {
			for _, name := range []string{"turbidity", "ground"} {
				if set[name] {
					return clikit.Usagef("-%s is for the styles %s, not for -style %s", name, strings.Join(domeStyles, ", "), style)
				}
			}
		}
		if err := tskyCheckIntRange("face-size", faceSize, mediatrimsheet.MinSkyboxFaceSize, mediatrimsheet.MaxSkyboxFaceSize); err != nil {
			return err
		}
		if err := tskyCheckIntRange("width", width, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim); err != nil {
			return err
		}
		if err := tskyCheckIntRange("height", height, mediatexspecaa.MinTexSkyDim, mediatexspecaa.MaxTexSkyDim); err != nil {
			return err
		}
		if err := tskyCheckFloatRange("sun-elevation", sunElevation, mediatexspecaa.MinTexSkySunElevation, mediatexspecaa.MaxTexSkySunElevation); err != nil {
			return err
		}
		if math.IsNaN(sunAzimuth) || math.IsInf(sunAzimuth, 0) {
			return clikit.Usagef("-sun-azimuth must be finite, got %v", sunAzimuth)
		}
		if err := tskyCheckFloatRange("clouds", clouds, mediatexspecaa.MinTexSkyClouds, mediatexspecaa.MaxTexSkyClouds); err != nil {
			return err
		}
		set["stars"] = set["stars"] && stars != mediatexspecaa.DefaultTexSkyStars
		if set["stars"] && (math.IsNaN(stars) || stars < mediatexspecaa.MinTexSkyStars || stars > mediatexspecaa.MaxTexSkyStars) {
			return clikit.Usagef("-stars must be between %g and %g (or -1 for style default), got %v", mediatexspecaa.MinTexSkyStars, mediatexspecaa.MaxTexSkyStars, stars)
		}
		if err := tskyCheckFloatRange("turbidity", turbidity, mediatexspecaa.MinTexSkyTurbidity, mediatexspecaa.MaxTexSkyTurbidity); err != nil {
			return err
		}

		var sky *mediatrimsheet.SkyboxResult
		if dome {
			opts := mediatexspecaa.TexSkyOptions{
				Width: width, Height: height,
				Preset:       mediatexspecaa.TexSkyPreset(style),
				SunElevation: sunElevation, SunElevationSet: set["sun-elevation"],
				SunAzimuth: sunAzimuth,
				CloudsSet:  set["clouds"],
				Stars:      stars, StarsSet: set["stars"],
				Turbidity:   turbidity,
				GroundColor: groundColor,
				Seed:        seed,
			}
			if set["clouds"] {
				opts.Clouds = clouds
			}
			sky, err = tskyDome(opts, layout, faceSize)
		} else {
			opts := mediatrimsheet.DefaultSkyboxOptions(mediatrimsheet.SkyboxPreset(style))
			opts.Format, opts.FaceSize, opts.Width, opts.Height, opts.Seed = layout, faceSize, width, height, seed
			if set["sun-azimuth"] {
				opts.SunAzimuth = sunAzimuth
			}
			if set["sun-elevation"] {
				opts.SunElevation = sunElevation
			}
			if set["clouds"] {
				opts.Clouds = clouds
			}
			if set["stars"] {
				opts.Stars = stars
			}
			sky, err = mediatrimsheet.GenerateSkybox(opts)
		}
		if err != nil {
			return err
		}

		meta := sky.Metadata
		doc := tskyResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "texsky", Diagnostics: []diag.Diagnostic{}},
			Preset: meta.Preset, Layout: meta.Format, Seed: meta.Seed,
			SunElevation: meta.SunElevation, SunAzimuth: meta.SunAzimuth, SunDirection: meta.SunDirection,
			Clouds: meta.Clouds, Stars: meta.Stars,
			ZenithColor: meta.ZenithColor, HorizonColor: meta.HorizonColor, GroundColor: meta.GroundColor,
			SeamContinuity: meta.SeamContinuity,
		}
		if sky.Equirect != nil {
			m := mediatexspecaa.MeasureSky(sky.Equirect)
			doc.Width, doc.Height = m.Width, m.Height
			doc.MeanZenithLuma, doc.MeanHorizonLuma, doc.HorizontalSeamDiff = &m.MeanZenithLuma, &m.MeanHorizonLuma, &m.HorizontalSeamDiff
		}
		if layout == mediatrimsheet.SkyboxFormatEquirect {
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(out, sky.Equirect); err != nil {
				return err
			}
			doc.Output = out
		} else {
			doc.FaceSize, doc.OutDir = faceSize, out
			if doc.Files, err = tskyWriteFolder(out, sky); err != nil {
				return err
			}
			doc.MetadataFile = doc.Files["metadata"]
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			var parts []string
			if doc.FaceSize > 0 {
				parts = append(parts, fmt.Sprintf("6 faces of %dx%d", doc.FaceSize, doc.FaceSize))
			}
			if doc.Width > 0 {
				parts = append(parts, fmt.Sprintf("%dx%d", doc.Width, doc.Height))
			}
			fmt.Fprintf(w, "%s (%s, preset=%s, sunEl=%.1f, sunAz=%.1f, clouds=%.2f", cmp.Or(doc.Output, doc.OutDir), strings.Join(parts, " + "), doc.Preset, doc.SunElevation, doc.SunAzimuth, doc.Clouds)
			if doc.Width > 0 {
				fmt.Fprintf(w, ", zenithLuma=%.4f, horizonLuma=%.4f, seam=%.4f", *doc.MeanZenithLuma, *doc.MeanHorizonLuma, *doc.HorizontalSeamDiff)
			}
			if doc.SeamContinuity != nil {
				fmt.Fprintf(w, ", faceSeam=%.2f", doc.SeamContinuity.MeanChannelDiff)
			}
			fmt.Fprintln(w, ")")
		})
	}
}

// tskyDome lays out a sky of the mediatexspecaa styles as mediatrimsheet.GenerateSkybox does its own.
func tskyDome(opts mediatexspecaa.TexSkyOptions, layout mediatrimsheet.SkyboxFormat, faceSize int) (*mediatrimsheet.SkyboxResult, error) {
	sky, err := mediatexspecaa.NewTexSky(opts)
	if err != nil {
		return nil, err
	}
	var equirect *image.NRGBA
	if layout != mediatrimsheet.SkyboxFormatCubemap {
		equirect, _ = sky.Equirect()
	}
	return mediatrimsheet.LayOutSky(sky.Color, equirect, mediatrimsheet.SkyboxMetadata{
		Preset:       string(opts.Preset),
		Format:       string(layout),
		FaceSize:     faceSize,
		Seed:         opts.Seed,
		SunAzimuth:   opts.SunAzimuth,
		SunElevation: sky.SunElevation(),
		Clouds:       sky.Clouds(),
		Stars:        sky.Stars(),
		SunDirection: sky.SunDirection(),
	}), nil
}

// tskyWriteFolder writes the faces of sky into dir and, for the both layout, its equirectangular image and skybox.json, and returns the path of each by what it holds.
func tskyWriteFolder(dir string, sky *mediatrimsheet.SkyboxResult) (map[string]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	files, names := map[string]string{}, map[string]string{}
	write := func(key, name string, img *image.NRGBA) error {
		files[key], names[key] = filepath.Join(dir, name), name
		return mediaexr.WritePNG(files[key], img)
	}
	for _, face := range mediatrimsheet.CubemapFaces() {
		if err := write(string(face), string(face)+".png", sky.Faces[face]); err != nil {
			return nil, err
		}
	}
	if sky.Equirect == nil {
		return files, nil
	}
	if err := write("equirect", "skybox.png", sky.Equirect); err != nil {
		return nil, err
	}
	meta := sky.Metadata
	meta.Files = names
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(meta); err != nil {
		return nil, err
	}
	files["metadata"] = filepath.Join(dir, "skybox.json")
	return files, mediaexr.WriteFile(files["metadata"], buf.Bytes())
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
