package clirestored

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/toonshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// shaderCommand synthesizes stylized NPR shader lookup textures (toon ramps, MatCaps, TAM hatch packs and Fresnel rim LUTs).
var ShaderCommand = &cliassemble2.Command{
	Name:    "shader",
	Summary: "Generate stylized NPR shader lookup textures (toon ramps, MatCaps, TAM hatch packs, rim LUTs) and the engine toon shaders that read them",
	Define:  defineShader,
	Out:     clikit.OutByStyle,
}

type ShaderResult struct {
	clicore.JSONResult
	Type          string   `json:"type"`
	Width         int      `json:"width,omitempty"`
	Height        int      `json:"height,omitempty"`
	Output        string   `json:"output,omitempty"`
	OutDir        string   `json:"outDir,omitempty"`
	Files         []string `json:"files,omitempty"`
	Manifest      string   `json:"manifest,omitempty"`
	Bands         int      `json:"bands,omitempty"`
	Softness      float64  `json:"softness,omitempty"`
	TwoD          bool     `json:"twoD,omitempty"`
	Preset        string   `json:"preset,omitempty"`
	Pattern       string   `json:"pattern,omitempty"`
	Scale         int      `json:"scale,omitempty"`
	Seed          int64    `json:"seed,omitempty"`
	Power         float64  `json:"power,omitempty"`
	Threshold     float64  `json:"threshold,omitempty"`
	ShadowColor   string   `json:"shadowColor,omitempty"`
	MidColor      string   `json:"midColor,omitempty"`
	LitColor      string   `json:"litColor,omitempty"`
	SpecularColor string   `json:"specularColor,omitempty"`
	RimColor      string   `json:"rimColor,omitempty"`
	// Engines are the engines -engine wrote toon shaders for, each in OutDir/<engine>.
	Engines []string `json:"engines,omitempty"`
}

type ShaderPackManifest struct {
	ToonRamp shaderPackToonEntry   `json:"toonRamp"`
	MatCap   shaderPackMatCapEntry `json:"matcap"`
	TAM      shaderPackTAMEntry    `json:"tam"`
	RimLUT   shaderPackRimEntry    `json:"rimLut"`
	// Parameters are the toon shaders' material parameters, under the names every engine's shader declares, with the values the pack's textures were made with.
	Parameters toonshader.Parameters `json:"parameters"`
}

type shaderPackToonEntry struct {
	File          string  `json:"file"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Bands         int     `json:"bands"`
	Softness      float64 `json:"softness"`
	TwoD          bool    `json:"twoD"`
	ShadowColor   string  `json:"shadowColor"`
	MidColor      string  `json:"midColor"`
	LitColor      string  `json:"litColor"`
	SpecularColor string  `json:"specularColor"`
}

type shaderPackMatCapEntry struct {
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Preset string `json:"preset"`
}

type shaderPackTAMEntry struct {
	File     string   `json:"file"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Pattern  string   `json:"pattern"`
	Scale    int      `json:"scale"`
	Seed     int64    `json:"seed"`
	Channels []string `json:"channels"`
}

type shaderPackRimEntry struct {
	File      string  `json:"file"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Power     float64 `json:"power"`
	Threshold float64 `json:"threshold"`
	Softness  float64 `json:"softness"`
	RimColor  string  `json:"rimColor"`
}

func defineShader(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		modeStr       string
		out           string
		sizeStr       string
		bands         int
		softness      float64
		shadowColor   string
		midColor      string
		litColor      string
		specularColor string
		twoD          bool
		presetStr     string
		patternStr    string
		scale         int
		seed          int64
		power         float64
		threshold     float64
		rimColor      string
		engineStr     string
		outlineColor  string
		outlineWidth  float64
		asJSON        bool
	)

	fs.StringVar(&modeStr, "type", string(mediatrimsheet.DefaultShaderType),
		fmt.Sprintf("shader LUT `mode`: %s", strings.Join(mediatrimsheet.ShaderTypes(), ", ")))
	fs.StringVar(&out, "o", "", "output `path`: the .png of a toon-ramp, matcap, rim-lut or packed hatch texture, or the folder of a pack (toon_ramp.png, matcap.png, tam.png, rim_lut.png, shader_pack.json) or of hatch levels (hatch_0..3.png and tam.png) (required)")
	fs.StringVar(&sizeStr, "size", "", "optional texture size `N|WxH` (defaults: 256x16 toon-ramp, 256x256 2D toon-ramp, 512 matcap, 256 hatch/rim-lut)")
	fs.IntVar(&bands, "bands", mediatrimsheet.DefaultToonBands,
		fmt.Sprintf("toon-ramp cel band count `N` (%d-%d)", mediatrimsheet.MinToonBands, mediatrimsheet.MaxToonBands))
	fs.Float64Var(&softness, "softness", mediatrimsheet.DefaultToonSoftness, "band / rim transition softness `0..1` (0 = crisp step)")
	fs.StringVar(&shadowColor, "shadow-color", mediatrimsheet.DefaultToonShadowColor, "toon-ramp shadow hex `#rrggbb`")
	fs.StringVar(&midColor, "mid-color", mediatrimsheet.DefaultToonMidColor, "toon-ramp midtone hex `#rrggbb`")
	fs.StringVar(&litColor, "lit-color", mediatrimsheet.DefaultToonLitColor, "toon-ramp lit hex `#rrggbb`")
	fs.StringVar(&specularColor, "specular-color", "", "optional toon-ramp specular highlight hex `#rrggbb` (defaults to #ffffff for 4+ bands)")
	fs.BoolVar(&twoD, "2d", false, "enable 2D skin/SSS curvature vertical axis on toon-ramp with warm shadow-terminator shift")
	fs.StringVar(&presetStr, "finish", string(mediatrimsheet.DefaultMatCapPreset),
		fmt.Sprintf("matcap `finish`: %s", strings.Join(mediatrimsheet.MatCapPresets(), ", ")))
	fs.StringVar(&patternStr, "pattern", string(mediatrimsheet.DefaultHatchPattern),
		fmt.Sprintf("seamless TAM hatch `pattern`: %s", strings.Join(mediatrimsheet.HatchPatterns(), ", ")))
	fs.IntVar(&scale, "scale", mediatrimsheet.DefaultHatchScale,
		fmt.Sprintf("integer tiling frequency `N` for hatch patterns (%d-%d)", mediatrimsheet.MinHatchScale, mediatrimsheet.MaxHatchScale))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultHatchSeed, "deterministic integer `seed` for hatch patterns")
	fs.Float64Var(&power, "power", mediatrimsheet.DefaultRimPower, "Fresnel rim exponent `N` (> 0)")
	fs.Float64Var(&threshold, "threshold", mediatrimsheet.DefaultRimThreshold, "stylized rim-light cutoff `0..1` (0 = smooth Fresnel)")
	fs.StringVar(&rimColor, "rim-color", mediatrimsheet.DefaultRimColor, "rim-lut highlight hex `#rrggbb`")
	fs.StringVar(&engineStr, "engine", "", "pack: also write toon shaders that read the pack for the `engines` "+strings.Join(toonshader.Targets, ", ")+" (comma-separated), each in the folder <engine> of -o")
	fs.StringVar(&outlineColor, "outline-color", toonshader.DefaultOutlineColor, "pack: toon shader outline hex `#rrggbb` (kiln_outline_color in shader_pack.json)")
	fs.Float64Var(&outlineWidth, "outline-width", toonshader.DefaultOutlineWidth, fmt.Sprintf("pack: toon shader outline width in `pixels` at the render target's height, 0-%g (kiln_outline_width)", toonshader.MaxOutlineWidth))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a.KitIO(), fs, "finish", tmcpVariant)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clicore.Usagef("shader takes no positional arguments, got %d", len(args))
		}
		mode, err := mediatrimsheet.ParseShaderType(modeStr)
		if err != nil {
			return clicore.Usagef("-type: %v", err)
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < 0 || softness > 1 {
			return clicore.Usagef("-softness must be between 0 and 1, got %v", softness)
		}

		// -o is the .png of one texture, or the folder of a pack or of the levels of a hatch.
		out = strings.TrimSpace(out)
		var outDir string
		if mode == mediatrimsheet.ShaderPack || mode == mediatrimsheet.ShaderHatch && !strings.EqualFold(filepath.Ext(out), ".png") {
			outDir, out = out, ""
			err = clikit.CheckFolderOut(outDir)
		} else {
			err = clikit.CheckTextureOut(out, false)
		}
		if err != nil {
			return err
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if mode != mediatrimsheet.ShaderPack {
			for _, f := range []string{"engine", "outline-color", "outline-width"} {
				if set[f] {
					return clicore.Usagef("-%s needs -type pack", f)
				}
			}
		}
		var engines []string
		for e := range strings.SplitSeq(engineStr, ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e == "" {
				continue
			}
			if !slices.Contains(toonshader.Targets, e) {
				return clicore.Usagef("-engine %q: want one of %s", e, strings.Join(toonshader.Targets, ", "))
			}
			if !slices.Contains(engines, e) {
				engines = append(engines, e)
			}
		}
		if set["engine"] && len(engines) == 0 {
			return clicore.Usagef("-engine names no engines")
		}

		reqW, reqH, hasSize, err := parseShaderSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-size: %v", err)
		}

		switch mode {
		case mediatrimsheet.ShaderToonRamp:
			if out == "" {
				return clicore.Usagef("shader -type toon-ramp needs -o <toon_ramp.png>")
			}
			w, h := mediatrimsheet.DefaultToonRampWidth, mediatrimsheet.DefaultToonRampHeight
			if twoD {
				h = mediatrimsheet.DefaultToonRamp2DHeight
			}
			if hasSize {
				w = reqW
				if reqH > 0 {
					h = reqH
				} else if twoD {
					h = reqW
				}
			}
			res, err := mediatrimsheet.GenerateToonRamp(mediatrimsheet.ToonRampOptions{
				Width:         w,
				Height:        h,
				Bands:         bands,
				Softness:      softness,
				ShadowColor:   shadowColor,
				MidColor:      midColor,
				LitColor:      litColor,
				SpecularColor: specularColor,
				TwoD:          twoD,
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := climesh.WritePNGFile(out, res.Image); err != nil {
				return err
			}
			doc := ShaderResult{
				JSONResult:    clicore.JSONResult{Version: clicore.JsonVersion, Command: "shader", Diagnostics: []diag.Diagnostic{}},
				Type:          string(mode),
				Width:         res.Width,
				Height:        res.Height,
				Output:        out,
				Bands:         res.Bands,
				Softness:      res.Softness,
				TwoD:          res.TwoD,
				ShadowColor:   res.ShadowColor,
				MidColor:      res.MidColor,
				LitColor:      res.LitColor,
				SpecularColor: res.SpecularColor,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				dim := "1D"
				if res.TwoD {
					dim = "2D SSS"
				}
				fmt.Fprintf(w, "generated %s toon ramp (%dx%d px, %d bands, softness=%.2f) -> %s\n",
					dim, res.Width, res.Height, res.Bands, res.Softness, out)
			})

		case mediatrimsheet.ShaderMatCap:
			if out == "" {
				return clicore.Usagef("shader -type matcap needs -o <matcap.png>")
			}
			preset, err := mediatrimsheet.ParseMatCapPreset(presetStr)
			if err != nil {
				return clicore.Usagef("-finish must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatrimsheet.MatCapPresets(), tmcpVariant), ", "), presetStr)
			}
			sz := mediatrimsheet.DefaultMatCapSize
			if hasSize {
				if reqH > 0 && reqW != reqH {
					return clicore.Usagef("matcap requires a square -size, got %dx%d", reqW, reqH)
				}
				sz = reqW
			}
			res, err := mediatrimsheet.GenerateMatCap(mediatrimsheet.MatCapOptions{
				Preset: preset,
				Size:   sz,
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := climesh.WritePNGFile(out, res.Image); err != nil {
				return err
			}
			doc := ShaderResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "shader", Diagnostics: []diag.Diagnostic{}},
				Type:       string(mode),
				Width:      res.Size,
				Height:     res.Size,
				Output:     out,
				Preset:     string(res.Preset),
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s matcap (%dx%d px) -> %s\n", res.Preset, res.Size, res.Size, out)
			})

		case mediatrimsheet.ShaderHatch:
			if out == "" && outDir == "" {
				return clicore.Usagef("shader -type hatch needs -o <tam.png or folder>")
			}
			pattern, err := mediatrimsheet.ParseHatchPattern(patternStr)
			if err != nil {
				return clicore.Usagef("-pattern: %v", err)
			}
			sz := mediatrimsheet.DefaultHatchSize
			if hasSize {
				if reqH > 0 && reqW != reqH {
					return clicore.Usagef("hatch requires a square -size, got %dx%d", reqW, reqH)
				}
				sz = reqW
			}
			res, err := mediatrimsheet.GenerateHatch(mediatrimsheet.HatchOptions{
				Pattern: pattern,
				Size:    sz,
				Scale:   scale,
				Seed:    seed,
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}

			var files []string
			if outDir != "" {
				if err := os.MkdirAll(outDir, 0o755); err != nil {
					return fmt.Errorf("create output directory %s: %w", outDir, err)
				}
				for i := 0; i < 4; i++ {
					p := filepath.Join(outDir, fmt.Sprintf("hatch_%d.png", i))
					if err := mediaexr.WritePNG(p, res.Levels[i]); err != nil {
						return err
					}
					files = append(files, p)
				}
				tamPath := filepath.Join(outDir, "tam.png")
				if err := mediaexr.WritePNG(tamPath, res.Packed); err != nil {
					return err
				}
				files = append(files, tamPath)
			}
			if out != "" {
				if err := climesh.WritePNGFile(out, res.Packed); err != nil {
					return err
				}
				files = append(files, out)
			}
			doc := ShaderResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "shader", Diagnostics: []diag.Diagnostic{}},
				Type:       string(mode),
				Width:      res.Size,
				Height:     res.Size,
				Output:     out,
				OutDir:     outDir,
				Files:      files,
				Pattern:    string(res.Pattern),
				Scale:      res.Scale,
				Seed:       res.Seed,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				target := out
				if outDir != "" {
					target = outDir + " (hatch_0..3.png, tam.png)"
				}
				fmt.Fprintf(w, "generated %s 4-level TAM (%dx%d px, scale=%d, seed=%d) -> %s\n",
					res.Pattern, res.Size, res.Size, res.Scale, res.Seed, target)
			})

		case mediatrimsheet.ShaderRimLUT:
			if out == "" {
				return clicore.Usagef("shader -type rim-lut needs -o <rim_lut.png>")
			}
			w, h := mediatrimsheet.DefaultRimLUTSize, mediatrimsheet.DefaultRimLUTSize
			if hasSize {
				w = reqW
				if reqH > 0 {
					h = reqH
				} else {
					h = reqW
				}
			}
			res, err := mediatrimsheet.GenerateRimLUT(mediatrimsheet.RimLUTOptions{
				Width:     w,
				Height:    h,
				Power:     power,
				Threshold: threshold,
				Softness:  softness,
				RimColor:  rimColor,
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := climesh.WritePNGFile(out, res.Image); err != nil {
				return err
			}
			doc := ShaderResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "shader", Diagnostics: []diag.Diagnostic{}},
				Type:       string(mode),
				Width:      res.Width,
				Height:     res.Height,
				Output:     out,
				Power:      res.Power,
				Threshold:  res.Threshold,
				Softness:   res.Softness,
				RimColor:   res.RimColor,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated 2D Fresnel rim LUT (%dx%d px, power=%.2f, threshold=%.2f) -> %s\n",
					res.Width, res.Height, res.Power, res.Threshold, out)
			})

		case mediatrimsheet.ShaderPack:
			if outDir == "" {
				return clicore.Usagef("shader -type pack needs -o <folder>")
			}
			preset, err := mediatrimsheet.ParseMatCapPreset(presetStr)
			if err != nil {
				return clicore.Usagef("-finish must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatrimsheet.MatCapPresets(), tmcpVariant), ", "), presetStr)
			}
			pattern, err := mediatrimsheet.ParseHatchPattern(patternStr)
			if err != nil {
				return clicore.Usagef("-pattern: %v", err)
			}

			rampW, rampH := mediatrimsheet.DefaultToonRampWidth, mediatrimsheet.DefaultToonRampHeight
			if twoD {
				rampH = mediatrimsheet.DefaultToonRamp2DHeight
			}
			matcapSz := mediatrimsheet.DefaultMatCapSize
			hatchSz := mediatrimsheet.DefaultHatchSize
			rimW, rimH := mediatrimsheet.DefaultRimLUTSize, mediatrimsheet.DefaultRimLUTSize
			if hasSize {
				if reqH > 0 && reqW != reqH {
					return clicore.Usagef("pack requires a square -size N, got %dx%d", reqW, reqH)
				}
				rampW = reqW
				if twoD {
					rampH = reqW
				}
				matcapSz = reqW
				hatchSz = reqW
				rimW, rimH = reqW, reqW
			}

			pack, err := mediatrimsheet.GenerateShaderPack(mediatrimsheet.ShaderPackOptions{
				ToonRamp: mediatrimsheet.ToonRampOptions{
					Width:         rampW,
					Height:        rampH,
					Bands:         bands,
					Softness:      softness,
					ShadowColor:   shadowColor,
					MidColor:      midColor,
					LitColor:      litColor,
					SpecularColor: specularColor,
					TwoD:          twoD,
				},
				MatCap: mediatrimsheet.MatCapOptions{
					Preset: preset,
					Size:   matcapSz,
				},
				Hatch: mediatrimsheet.HatchOptions{
					Pattern: pattern,
					Size:    hatchSz,
					Scale:   scale,
					Seed:    seed,
				},
				RimLUT: mediatrimsheet.RimLUTOptions{
					Width:     rimW,
					Height:    rimH,
					Power:     power,
					Threshold: threshold,
					Softness:  softness,
					RimColor:  rimColor,
				},
			})
			if err != nil {
				return clicore.Usagef("%v", err)
			}

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fmt.Errorf("create output directory %s: %w", outDir, err)
			}

			rampPath := filepath.Join(outDir, "toon_ramp.png")
			matcapPath := filepath.Join(outDir, "matcap.png")
			tamPath := filepath.Join(outDir, "tam.png")
			rimPath := filepath.Join(outDir, "rim_lut.png")
			manifestPath := filepath.Join(outDir, "shader_pack.json")

			if err := mediaexr.WritePNG(rampPath, pack.ToonRamp.Image); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(matcapPath, pack.MatCap.Image); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(tamPath, pack.Hatch.Packed); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(rimPath, pack.RimLUT.Image); err != nil {
				return err
			}

			params := toonshader.PackParameters(pack.ToonRamp.Bands, pack.ToonRamp.Softness, pack.ToonRamp.SpecularColor, outlineColor, outlineWidth)
			if err := params.Validate(); err != nil {
				return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "toonshader: "))
			}

			manifest := ShaderPackManifest{
				ToonRamp: shaderPackToonEntry{
					File:          "toon_ramp.png",
					Width:         pack.ToonRamp.Width,
					Height:        pack.ToonRamp.Height,
					Bands:         pack.ToonRamp.Bands,
					Softness:      pack.ToonRamp.Softness,
					TwoD:          pack.ToonRamp.TwoD,
					ShadowColor:   pack.ToonRamp.ShadowColor,
					MidColor:      pack.ToonRamp.MidColor,
					LitColor:      pack.ToonRamp.LitColor,
					SpecularColor: pack.ToonRamp.SpecularColor,
				},
				MatCap: shaderPackMatCapEntry{
					File:   "matcap.png",
					Width:  pack.MatCap.Size,
					Height: pack.MatCap.Size,
					Preset: string(pack.MatCap.Preset),
				},
				TAM: shaderPackTAMEntry{
					File:     "tam.png",
					Width:    pack.Hatch.Size,
					Height:   pack.Hatch.Size,
					Pattern:  string(pack.Hatch.Pattern),
					Scale:    pack.Hatch.Scale,
					Seed:     pack.Hatch.Seed,
					Channels: []string{"level0_light", "level1_mid_light", "level2_mid_dark", "level3_dark"},
				},
				RimLUT: shaderPackRimEntry{
					File:      "rim_lut.png",
					Width:     pack.RimLUT.Width,
					Height:    pack.RimLUT.Height,
					Power:     pack.RimLUT.Power,
					Threshold: pack.RimLUT.Threshold,
					Softness:  pack.RimLUT.Softness,
					RimColor:  pack.RimLUT.RimColor,
				},
				Parameters: params,
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(manifest); err != nil {
				return fmt.Errorf("encode shader pack manifest: %w", err)
			}
			if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
				return err
			}

			files := []string{rampPath, matcapPath, tamPath, rimPath, manifestPath}
			for _, e := range engines {
				packDir := ".."
				if e == toonshader.TargetNSGo {
					// NSGo Game names the shader and the textures by their paths from the project root, the nearest directory at or above the pack holding game.yaml, else the pack itself.
					if packDir, err = nsgoPackDir(outDir); err != nil {
						return err
					}
				}
				shaders, err := toonshader.PackFiles(e, params, packDir)
				if err != nil {
					return err
				}
				dir := filepath.Join(outDir, e)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return fmt.Errorf("create output directory %s: %w", dir, err)
				}
				for _, f := range shaders {
					p := filepath.Join(dir, f.Name)
					if err := mediaexr.WriteFile(p, f.Data); err != nil {
						return err
					}
					files = append(files, p)
				}
			}
			doc := ShaderResult{
				JSONResult:    clicore.JSONResult{Version: clicore.JsonVersion, Command: "shader", Diagnostics: []diag.Diagnostic{}},
				Type:          string(mode),
				OutDir:        outDir,
				Files:         files,
				Manifest:      manifestPath,
				Bands:         pack.ToonRamp.Bands,
				Softness:      pack.ToonRamp.Softness,
				TwoD:          pack.ToonRamp.TwoD,
				Preset:        string(pack.MatCap.Preset),
				Pattern:       string(pack.Hatch.Pattern),
				Scale:         pack.Hatch.Scale,
				Seed:          pack.Hatch.Seed,
				Power:         pack.RimLUT.Power,
				Threshold:     pack.RimLUT.Threshold,
				ShadowColor:   pack.ToonRamp.ShadowColor,
				MidColor:      pack.ToonRamp.MidColor,
				LitColor:      pack.ToonRamp.LitColor,
				SpecularColor: pack.ToonRamp.SpecularColor,
				RimColor:      pack.RimLUT.RimColor,
				Engines:       engines,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated stylized shader pack (preset=%s, pattern=%s, bands=%d) -> %s (toon_ramp.png, matcap.png, tam.png, rim_lut.png, shader_pack.json)\n",
					pack.MatCap.Preset, pack.Hatch.Pattern, pack.ToonRamp.Bands, outDir)
				for _, e := range engines {
					fmt.Fprintf(w, "wrote %s toon shaders -> %s\n", e, filepath.Join(outDir, e))
				}
			})
		}

		return clicore.Usagef("unsupported shader type %q", mode)
	}
}

// nsgoPackDir is the slash-separated path of the pack directory dir from its NSGo Game project root.
func nsgoPackDir(dir string) (string, error) {
	root, err := climesh.NSGoProjectRoot(dir)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// parseShaderSize parses "" (unset), "N" (single dimension), or "WxH".
func parseShaderSize(raw string) (w, h int, set bool, err error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, 0, false, nil
	}
	if ws, hs, ok := strings.Cut(s, "x"); ok {
		w, errW := strconv.Atoi(ws)
		h, errH := strconv.Atoi(hs)
		if errW != nil || errH != nil || w < 1 || h < 1 {
			return 0, 0, false, fmt.Errorf("want N or WxH with positive integers, got %q", raw)
		}
		return w, h, true, nil
	}
	n, errN := strconv.Atoi(s)
	if errN != nil || n < 1 {
		return 0, 0, false, fmt.Errorf("want N or WxH with positive integers, got %q", raw)
	}
	return n, 0, true, nil
}
