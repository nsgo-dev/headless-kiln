package cmdsk

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// skyboxCommand bakes seamless 6-face game cubemaps and 2:1 equirectangular procedural skyboxes.
var SkyboxCommand = &clikit.Command{
	Name:    "skybox",
	Summary: "Bake seamless 6-face game cubemaps and 2:1 equirectangular procedural skyboxes",
	Define:  defineSkybox,
	Out:     clikit.OutFolder,
}

type skyboxResult struct {
	clikit.Result
	Preset         string                           `json:"preset"`
	Format         string                           `json:"format"`
	FaceSize       int                              `json:"faceSize"`
	EquirectWidth  int                              `json:"equirectWidth,omitempty"`
	EquirectHeight int                              `json:"equirectHeight,omitempty"`
	Seed           int64                            `json:"seed"`
	SunAzimuth     float64                          `json:"sunAzimuth"`
	SunElevation   float64                          `json:"sunElevation"`
	Clouds         float64                          `json:"clouds"`
	Stars          float64                          `json:"stars"`
	SunDirection   [3]float64                       `json:"sunDirection"`
	ZenithColor    [3]float64                       `json:"zenithColor"`
	HorizonColor   [3]float64                       `json:"horizonColor"`
	GroundColor    [3]float64                       `json:"groundColor"`
	SeamContinuity *mediatrimsheet.SkyboxSeamReport `json:"seamContinuity,omitempty"`
	OutDir         string                           `json:"outDir"`
	Files          map[string]string                `json:"files"`
	MetadataFile   string                           `json:"metadataFile,omitempty"`
}

func defineSkybox(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	def := mediatrimsheet.DefaultSkyboxOptions(mediatrimsheet.DefaultSkyboxPreset)
	var (
		preset       = string(def.Preset)
		format       = string(def.Format)
		faceSize     = def.FaceSize
		sunAzimuth   = def.SunAzimuth
		sunElevation = def.SunElevation
		clouds       = def.Clouds
		stars        = def.Stars
		seed         = def.Seed
		outDir       string
		asJSON       bool
	)

	fs.StringVar(&preset, "style", string(def.Preset),
		fmt.Sprintf("skybox `style`: %s", strings.Join(mediatrimsheet.SkyboxPresets(), ", ")))
	fs.StringVar(&format, "format", string(def.Format),
		fmt.Sprintf("output `format`: %s", strings.Join(mediatrimsheet.SkyboxFormats(), ", ")))
	fs.IntVar(&faceSize, "face-size", def.FaceSize,
		fmt.Sprintf("cubemap face resolution in `pixels` (%d-%d); equirectangular output is 2*N x N", mediatrimsheet.MinSkyboxFaceSize, mediatrimsheet.MaxSkyboxFaceSize))
	fs.Float64Var(&sunAzimuth, "sun-azimuth", def.SunAzimuth,
		"sun/moon azimuth angle in `degrees` (0=+X, 90=+Z; overrides style default)")
	fs.Float64Var(&sunElevation, "sun-elevation", def.SunElevation,
		"sun/moon elevation angle in `degrees` (-90..90; overrides style default)")
	fs.Float64Var(&clouds, "clouds", def.Clouds,
		"cloud or mist coverage `amount` in [0, 1] (overrides style default)")
	fs.Float64Var(&stars, "stars", def.Stars,
		"starfield or ember intensity `amount` in [0, 1] (overrides style default)")
	fs.Int64Var(&seed, "seed", def.Seed, "deterministic integer `seed`")
	fs.StringVar(&outDir, "o", "", "output `folder` for cubemap faces, equirectangular PNG and metadata (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("skybox takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex skybox requires -o <folder>")
		}

		p, err := mediatrimsheet.ParseSkyboxPreset(preset)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		f, err := mediatrimsheet.ParseSkyboxFormat(format)
		if err != nil {
			return clikit.Usagef("-format: %v", err)
		}

		set := map[string]bool{}
		fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })

		opts := mediatrimsheet.DefaultSkyboxOptions(p)
		opts.Format = f
		opts.FaceSize = faceSize
		opts.Seed = seed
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

		res, err := mediatrimsheet.GenerateSkybox(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		files := make(map[string]string, 8)
		relFiles := make(map[string]string, 8)

		if res.Faces != nil {
			for _, face := range mediatrimsheet.CubemapFaces() {
				name := string(face) + ".png"
				path := filepath.Join(outDir, name)
				if err := mediaexr.WritePNG(path, res.Faces[face]); err != nil {
					return err
				}
				files[string(face)] = path
				relFiles[string(face)] = name
			}
		}

		if res.Equirect != nil {
			name := "skybox.png"
			path := filepath.Join(outDir, name)
			if err := mediaexr.WritePNG(path, res.Equirect); err != nil {
				return err
			}
			files["equirect"] = path
			relFiles["equirect"] = name
		}

		metaFile := ""
		if opts.Format == mediatrimsheet.SkyboxFormatBoth {
			res.Metadata.Files = relFiles
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res.Metadata); err != nil {
				return err
			}
			metaFile = filepath.Join(outDir, "skybox.json")
			if err := mediaexr.WriteFile(metaFile, buf.Bytes()); err != nil {
				return err
			}
			files["metadata"] = metaFile
		}

		doc := skyboxResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "skybox",
				Diagnostics: []diag.Diagnostic{},
			},
			Preset:         res.Metadata.Preset,
			Format:         res.Metadata.Format,
			FaceSize:       res.Metadata.FaceSize,
			EquirectWidth:  res.Metadata.EquirectWidth,
			EquirectHeight: res.Metadata.EquirectHeight,
			Seed:           res.Metadata.Seed,
			SunAzimuth:     res.Metadata.SunAzimuth,
			SunElevation:   res.Metadata.SunElevation,
			Clouds:         res.Metadata.Clouds,
			Stars:          res.Metadata.Stars,
			SunDirection:   res.Metadata.SunDirection,
			ZenithColor:    res.Metadata.ZenithColor,
			HorizonColor:   res.Metadata.HorizonColor,
			GroundColor:    res.Metadata.GroundColor,
			SeamContinuity: res.Metadata.SeamContinuity,
			OutDir:         outDir,
			Files:          files,
			MetadataFile:   metaFile,
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			var parts []string
			if res.Faces != nil {
				parts = append(parts, fmt.Sprintf("6x %dx%d faces", opts.FaceSize, opts.FaceSize))
			}
			if res.Equirect != nil {
				parts = append(parts, fmt.Sprintf("%dx%d equirect", res.Metadata.EquirectWidth, res.Metadata.EquirectHeight))
			}
			if metaFile != "" {
				parts = append(parts, "skybox.json")
			}
			seam := ""
			if res.Metadata.SeamContinuity != nil {
				seam = fmt.Sprintf(", seamMeanDiff=%.2f", res.Metadata.SeamContinuity.MeanChannelDiff)
			}
			fmt.Fprintf(w, "baked %s skybox (%s, seed=%d%s) -> %s\n",
				opts.Preset, strings.Join(parts, " + "), opts.Seed, seam, outDir)
		})
	}
}
