package clirestored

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
)

// iblCommand bakes PBR IBL assets (L2 SH9, diffuse irradiance map, GGX prefiltered specular mips and BRDF LUT).
var IblCommand = &cliassemble2.Command{
	Name:    "ibl",
	Args:    "[env.hdr|.exr]",
	Summary: "Bake PBR IBL assets: L2 SH9 irradiance, diffuse irradiance map, GGX prefiltered specular mips and BRDF LUT",
	Define:  defineIBL,
}

type iblMipResult struct {
	Level     int     `json:"level"`
	Roughness float64 `json:"roughness"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	File      string  `json:"file"`
	PixelHash string  `json:"pixelHash"`
}

type IblResult struct {
	clicore.JSONResult
	Source         string         `json:"source,omitempty"`
	SkyPreset      string         `json:"skyPreset,omitempty"`
	SH9            [][3]float32   `json:"sh9,omitempty"`
	IrradianceFile string         `json:"irradianceFile,omitempty"`
	IrradianceHash string         `json:"irradianceHash,omitempty"`
	PrefilterDir   string         `json:"prefilterDir,omitempty"`
	PrefilterMips  []iblMipResult `json:"prefilterMips,omitempty"`
	BRDFLUTFile    string         `json:"brdfLutFile,omitempty"`
	BRDFLUTSize    int            `json:"brdfLutSize,omitempty"`
	BRDFLUTHash    string         `json:"brdfLutHash,omitempty"`
}

func defineIBL(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		skyPreset       string
		skySize         = clicore.Size{W: 256, H: 128}
		irradianceOut   string
		irradianceSize  = clicore.Size{W: 64, H: 32}
		prefilterDir    string
		prefilterFormat = rendercore.FormatHDR
		mips            = 5
		prefilterSize   = clicore.Size{W: 128, H: 64}
		samples         = 64
		brdfLUTOut      string
		lutSize         = 128
		exposureEV      float64
		tonemap         = "aces"
		asJSON          bool
	)

	fs.StringVar(&skyPreset, "sky-preset", "", "generate a Nishita physical sky `preset` (noon, golden-hour, sunset, overcast or twilight) instead of reading an environment file")
	fs.Var(&skySize, "sky-size", "equirectangular resolution `N|WxH` when generating a sky via -sky-preset (default 256x128)")
	fs.StringVar(&irradianceOut, "irradiance", "", "output diffuse irradiance equirectangular map `file` (.hdr, .exr or .png)")
	fs.Var(&irradianceSize, "irradiance-size", "diffuse irradiance map size `N|WxH` (default 64x32)")
	fs.StringVar(&prefilterDir, "prefilter-dir", "", "output `directory` for GGX prefiltered specular roughness mip chain (mip_0..mip_N)")
	fs.StringVar(&prefilterFormat, "prefilter-format", rendercore.FormatHDR, "image `format` for prefiltered mips in -prefilter-dir: hdr, exr or png")
	fs.IntVar(&mips, "mips", 5, "number of GGX prefilter roughness mip `levels` (1-10)")
	fs.Var(&prefilterSize, "prefilter-size", "base (mip 0) resolution `N|WxH` for -prefilter-dir (default 128x64)")
	fs.IntVar(&samples, "samples", 64, "Hammersley GGX importance `samples` per texel for prefilter and BRDF LUT (1-4096)")
	fs.StringVar(&brdfLUTOut, "brdf-lut", "", "output 2D split-sum GGX BRDF integration LUT `file` (.png or .exr)")
	fs.IntVar(&lutSize, "lut-size", 128, "width and height in `pixels` for -brdf-lut (16-1024)")
	fs.Float64Var(&exposureEV, "exposure", 0, "exposure compensation in `EV` stops for .png tone-mapping")
	fs.StringVar(&tonemap, "tonemap", "aces", "tone-mapping `curve` for .png irradiance/prefilter outputs: none, reinhard, aces, neutral, agx or falsecolor")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("ibl takes at most one input environment file, got %d", len(args))
		}
		skyPreset = strings.TrimSpace(skyPreset)
		irradianceOut = strings.TrimSpace(irradianceOut)
		prefilterDir = strings.TrimSpace(prefilterDir)
		brdfLUTOut = strings.TrimSpace(brdfLUTOut)

		var envPath string
		if len(args) == 1 {
			envPath = strings.TrimSpace(args[0])
		}
		if envPath != "" && skyPreset != "" {
			return clicore.Usagef("cannot combine an input environment file with -sky-preset")
		}
		hasEnv := envPath != "" || skyPreset != ""
		if !hasEnv && brdfLUTOut == "" {
			return clicore.Usagef("provide an input .hdr/.exr environment file, -sky-preset, or -brdf-lut")
		}
		if !hasEnv && (irradianceOut != "" || prefilterDir != "") {
			return clicore.Usagef("-irradiance and -prefilter-dir require an input .hdr/.exr environment file or -sky-preset")
		}

		if mips < 1 || mips > 10 {
			return clicore.Usagef("-mips must be between 1 and 10, got %d", mips)
		}
		if samples < 1 || samples > 4096 {
			return clicore.Usagef("-samples must be between 1 and 4096, got %d", samples)
		}
		if lutSize < 16 || lutSize > 1024 {
			return clicore.Usagef("-lut-size must be between 16 and 1024, got %d", lutSize)
		}
		if math.IsNaN(exposureEV) || math.IsInf(exposureEV, 0) {
			return clicore.Usagef("-exposure must be a finite EV value, got %v", exposureEV)
		}
		if _, _, err := rendercore.ParseToneMap(tonemap); err != nil {
			return clicore.Usagef("-%v", err)
		}

		var irrFormat string
		if irradianceOut != "" {
			f, err := iblOutputFormat(irradianceOut)
			if err != nil {
				return clicore.Usagef("-irradiance %v", err)
			}
			irrFormat = f
		}
		prefilterFormat = strings.ToLower(strings.TrimSpace(prefilterFormat))
		switch prefilterFormat {
		case rendercore.FormatHDR, rendercore.FormatEXR, rendercore.FormatPNG:
		default:
			return clicore.Usagef("-prefilter-format must be hdr, exr or png, got %q", prefilterFormat)
		}
		var lutExt string
		if brdfLUTOut != "" {
			lutExt = strings.ToLower(filepath.Ext(brdfLUTOut))
			if lutExt != ".png" && lutExt != ".exr" {
				return clicore.Usagef("-brdf-lut %q must end in .png or .exr", brdfLUTOut)
			}
		}

		doc := IblResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "ibl"},
		}

		var envImg *renderpasses.LinearImage
		if skyPreset != "" {
			normPreset, err := renderpasses.ParseNishitaPreset(skyPreset)
			if err != nil {
				return clicore.Usagef("-sky-preset: %v", err)
			}
			opts, err := renderpasses.NishitaPresetOptions(normPreset)
			if err != nil {
				return clicore.Usagef("-sky-preset: %v", err)
			}
			skyRes, err := renderpasses.GenerateNishitaSky(opts, skySize.W, skySize.H)
			if err != nil {
				return err
			}
			envImg = skyRes.Image
			doc.SkyPreset = normPreset
		} else if envPath != "" {
			img, err := loadIBLEnvironment(envPath)
			if err != nil {
				return err
			}
			envImg = img
			doc.Source = envPath
		}

		var sh renderpasses.SH9
		if envImg != nil {
			if irradianceOut != "" {
				irrImg, computedSH, err := renderpasses.BakeIrradiance(envImg, irradianceSize.W, irradianceSize.H)
				if err != nil {
					return err
				}
				sh = computedSH
				hash, err := writeIBLLinearOutput(irradianceOut, irrFormat, irrImg, exposureEV, tonemap)
				if err != nil {
					return err
				}
				doc.IrradianceFile = irradianceOut
				doc.IrradianceHash = hash
			} else {
				computedSH, err := renderpasses.ComputeSH9(envImg)
				if err != nil {
					return err
				}
				sh = computedSH
			}
			doc.SH9 = make([][3]float32, 9)
			copy(doc.SH9, sh[:])

			if prefilterDir != "" {
				if err := os.MkdirAll(prefilterDir, 0o755); err != nil {
					return err
				}
				prefOpts := renderpasses.IBLPrefilterOptions{
					Width:   prefilterSize.W,
					Height:  prefilterSize.H,
					Mips:    mips,
					Samples: samples,
				}
				prefMips, err := renderpasses.BakePrefilteredEnv(envImg, prefOpts)
				if err != nil {
					return err
				}
				ext := renderpasses.FormatExt(prefilterFormat)
				doc.PrefilterDir = prefilterDir
				doc.PrefilterMips = make([]iblMipResult, len(prefMips))
				for i, m := range prefMips {
					mipPath := filepath.Join(prefilterDir, fmt.Sprintf("mip_%d%s", m.Level, ext))
					hash, err := writeIBLLinearOutput(mipPath, prefilterFormat, m.Image, exposureEV, tonemap)
					if err != nil {
						return err
					}
					doc.PrefilterMips[i] = iblMipResult{
						Level:     m.Level,
						Roughness: m.Roughness,
						Width:     m.Image.Width,
						Height:    m.Image.Height,
						File:      mipPath,
						PixelHash: hash,
					}
				}
			}
		}

		if brdfLUTOut != "" {
			lutImg, err := renderpasses.BakeBRDFLUT(lutSize, samples)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(brdfLUTOut), 0o755); err != nil {
				return err
			}
			var hash string
			switch lutExt {
			case ".exr":
				exrImg := &mediaexr.LinearImage{Width: lutImg.Width, Height: lutImg.Height, Pix: lutImg.Pix}
				if err := mediaexr.WriteEXR(brdfLUTOut, exrImg); err != nil {
					return err
				}
				hash = renderpasses.PixelHashLinear(lutImg)
			case ".png":
				rgba, err := renderpasses.LinearDataToRGBA(lutImg)
				if err != nil {
					return err
				}
				if err := mediaexr.WritePNG(brdfLUTOut, rgba); err != nil {
					return err
				}
				hash = renderanime.PixelHashImage(rgba)
			}
			doc.BRDFLUTFile = brdfLUTOut
			doc.BRDFLUTSize = lutSize
			doc.BRDFLUTHash = hash
		}

		if !asJSON {
			var parts []string
			if len(doc.SH9) == 9 {
				parts = append(parts, renderpasses.FormatSH9Summary(sh))
			}
			if doc.IrradianceFile != "" {
				parts = append(parts, fmt.Sprintf("irradiance=%s", doc.IrradianceFile))
			}
			if doc.PrefilterDir != "" {
				parts = append(parts, fmt.Sprintf("prefilter=%s (%d mips)", doc.PrefilterDir, len(doc.PrefilterMips)))
			}
			if doc.BRDFLUTFile != "" {
				parts = append(parts, fmt.Sprintf("brdf-lut=%s (%dx%d)", doc.BRDFLUTFile, doc.BRDFLUTSize, doc.BRDFLUTSize))
			}
			fmt.Fprintln(a.Stdout, strings.Join(parts, ", "))
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func iblOutputFormat(path string) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".hdr":
		return rendercore.FormatHDR, nil
	case ".exr":
		return rendercore.FormatEXR, nil
	case ".png":
		return rendercore.FormatPNG, nil
	default:
		return "", fmt.Errorf("%q must end in .hdr, .exr or .png", path)
	}
}

func loadIBLEnvironment(path string) (*renderpasses.LinearImage, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".hdr" && ext != ".exr" {
		return nil, clicore.Usagef("input environment %q must end in .hdr or .exr", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if ext == ".exr" {
		if exrImg, err := mediaexr.DecodeEXR(bytes.NewReader(data)); err == nil {
			return &renderpasses.LinearImage{
				Width:  exrImg.Width,
				Height: exrImg.Height,
				Pix:    exrImg.Pix,
			}, nil
		}
	}
	return renderpasses.DecodeHDR(bytes.NewReader(data))
}

func writeIBLLinearOutput(outPath, format string, img *renderpasses.LinearImage, exposureEV float64, tonemap string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	switch format {
	case rendercore.FormatHDR:
		var buf bytes.Buffer
		if err := renderpasses.EncodeHDR(&buf, img); err != nil {
			return "", err
		}
		if err := mediaexr.WriteFile(outPath, buf.Bytes()); err != nil {
			return "", err
		}
		return renderpasses.PixelHashLinear(img), nil
	case rendercore.FormatEXR:
		exrImg := &mediaexr.LinearImage{Width: img.Width, Height: img.Height, Pix: img.Pix}
		if err := mediaexr.WriteEXR(outPath, exrImg); err != nil {
			return "", err
		}
		return renderpasses.PixelHashLinear(img), nil
	case rendercore.FormatPNG:
		rgba, err := renderpasses.ToneMapLinearToRGBA(img, exposureEV, tonemap)
		if err != nil {
			return "", err
		}
		if err := mediaexr.WritePNG(outPath, rgba); err != nil {
			return "", err
		}
		return renderanime.PixelHashImage(rgba), nil
	default:
		return "", fmt.Errorf("unsupported IBL output format %q", format)
	}
}
