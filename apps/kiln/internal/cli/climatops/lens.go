package climatops

import (
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// lensCommand generates 3D color-grading LUTs (.cube, 2D strip PNG, Hald-CLUT PNG) and applies them to PNG renders.
var LensCommand = &cliassemble2.Command{
	Name:    "lens",
	Summary: "Generate 3D color-grading LUTs (.cube, 2D strip PNG, Hald-CLUT PNG) and grade PNG images",
	Define:  defineLens,
}

type LensListResult struct {
	clicore.JSONResult
	Presets []mediatrimsheet.ColorLUTPresetInfo `json:"presets"`
}

type LensResult struct {
	clicore.JSONResult
	Preset      string     `json:"preset"`
	Format      string     `json:"format,omitempty"`
	LUTSize     int        `json:"lutSize,omitempty"`
	HaldLevel   int        `json:"haldLevel,omitempty"`
	Width       int        `json:"width,omitempty"`
	Height      int        `json:"height,omitempty"`
	Entries     int        `json:"entries,omitempty"`
	Input       string     `json:"input,omitempty"`
	Output      string     `json:"output,omitempty"`
	OutDir      string     `json:"outDir,omitempty"`
	Files       []string   `json:"files,omitempty"`
	Exposure    float64    `json:"exposure,omitempty"`
	Contrast    float64    `json:"contrast"`
	Saturation  float64    `json:"saturation"`
	Temperature float64    `json:"temperature,omitempty"`
	Tint        float64    `json:"tint,omitempty"`
	Lift        [3]float64 `json:"lift"`
	Gamma       [3]float64 `json:"gamma"`
	Gain        [3]float64 `json:"gain"`
}

func defineLens(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		presetStr   string
		formatStr   string
		lutSize     int
		haldLevel   int
		title       string
		out         string
		outDir      string
		applyIn     string
		exposure    float64
		contrast    float64
		saturation  float64
		temperature float64
		tint        float64
		liftStr     string
		gammaStr    string
		gainStr     string
		list        bool
		asJSON      bool
	)

	fs.StringVar(&presetStr, "preset", string(mediatrimsheet.DefaultColorLUTPreset),
		fmt.Sprintf("color-grading `preset`: %s", strings.Join(mediatrimsheet.ColorLUTPresetNames(), ", ")))
	fs.StringVar(&formatStr, "format", string(mediatrimsheet.DefaultColorLUTFormat),
		fmt.Sprintf("LUT output `format`: %s", strings.Join(mediatrimsheet.ColorLUTFormats(), ", ")))
	fs.IntVar(&lutSize, "lut-size", mediatrimsheet.DefaultColorLUTSize,
		fmt.Sprintf("3D LUT lattice size `N` per axis (%d-%d; strip is (N*N)xN, cube has N^3 entries)", mediatrimsheet.MinColorLUTSize, mediatrimsheet.MaxColorLUTSize))
	fs.IntVar(&haldLevel, "hald-level", mediatrimsheet.DefaultHaldLevel,
		fmt.Sprintf("Hald-CLUT `level` (%d-%d; image size is level^3 x level^3, e.g. 4=64x64, 8=512x512)", mediatrimsheet.MinHaldLevel, mediatrimsheet.MaxHaldLevel))
	fs.StringVar(&title, "title", "", "optional TITLE header written to .cube output (defaults to \"Kiln <preset>\")")
	fs.StringVar(&out, "o", "", "output `file` (.png for strip, hald or -apply; .cube for cube)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -format all (writes <preset>.cube, <preset>_strip.png, <preset>_hald.png)")
	fs.StringVar(&applyIn, "apply", "", "apply the generated 3D LUT via trilinear interpolation to input PNG `file` and write graded PNG to -o")
	fs.Float64Var(&exposure, "exposure", 0, "exposure adjustment in `EV` stops (-10..10)")
	fs.Float64Var(&contrast, "contrast", 1, "contrast `multiplier` around 0.5 pivot (>= 0)")
	fs.Float64Var(&saturation, "saturation", 1, "Rec.709 saturation `multiplier` (>= 0; 0 = monochrome)")
	fs.Float64Var(&temperature, "temperature", 0, "white-balance temperature shift `-1..1` (negative = cool, positive = warm)")
	fs.Float64Var(&tint, "tint", 0, "white-balance tint shift `-1..1` (negative = green, positive = magenta)")
	fs.StringVar(&liftStr, "lift", "0,0,0", "shadow lift RGB offset `r,g,b` (-1..1 per channel)")
	fs.StringVar(&gammaStr, "gamma", "1,1,1", "midtone gamma RGB `r,g,b` (> 0 per channel)")
	fs.StringVar(&gainStr, "gain", "1,1,1", "highlight gain RGB multiplier `r,g,b` (>= 0 per channel)")
	fs.BoolVar(&list, "list", false, "list available color-grading presets and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("lens takes no positional arguments, got %d", len(args))
		}
		if list {
			presets := mediatrimsheet.ColorLUTPresets()
			doc := LensListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Presets:    presets,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				for _, p := range presets {
					fmt.Fprintf(tw, "%s\t%s\n", p.Name, p.Description)
				}
				_ = tw.Flush()
			})
		}

		preset, err := mediatrimsheet.ParseColorLUTPreset(presetStr)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}
		format, err := mediatrimsheet.ParseColorLUTFormat(formatStr)
		if err != nil {
			return clicore.Usagef("-format: %v", err)
		}
		lift, err := parseRGBTriple(liftStr)
		if err != nil {
			return clicore.Usagef("-lift: %v", err)
		}
		gamma, err := parseRGBTriple(gammaStr)
		if err != nil {
			return clicore.Usagef("-gamma: %v", err)
		}
		gain, err := parseRGBTriple(gainStr)
		if err != nil {
			return clicore.Usagef("-gain: %v", err)
		}

		opts := mediatrimsheet.ColorGradeOptions{
			Preset:      preset,
			Size:        lutSize,
			Title:       title,
			Exposure:    exposure,
			Contrast:    contrast,
			Saturation:  saturation,
			Temperature: temperature,
			Tint:        tint,
			Lift:        lift,
			Gamma:       gamma,
			Gain:        gain,
		}

		// Image grading mode: -apply <in.png> -o <out.png>
		if strings.TrimSpace(applyIn) != "" {
			if strings.TrimSpace(out) == "" {
				return clicore.Usagef("lens -apply needs -o <graded.png>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".png") {
				return clicore.Usagef("-o must end in .png when using -apply, got %q", out)
			}
			lut, err := mediatrimsheet.GenerateColorLUT(opts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			f, err := os.Open(applyIn)
			if err != nil {
				return fmt.Errorf("open input image %s: %w", applyIn, err)
			}
			src, err := png.Decode(f)
			f.Close()
			if err != nil {
				return fmt.Errorf("decode PNG %s: %w", applyIn, err)
			}
			graded := lut.ApplyImage(src)
			if err := climesh.WritePNGFile(out, graded); err != nil {
				return err
			}
			b := graded.Bounds()
			doc := LensResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Preset:      string(preset),
				Format:      "apply",
				LUTSize:     lut.Size,
				Width:       b.Dx(),
				Height:      b.Dy(),
				Input:       applyIn,
				Output:      out,
				Exposure:    opts.Exposure,
				Contrast:    opts.Contrast,
				Saturation:  opts.Saturation,
				Temperature: opts.Temperature,
				Tint:        opts.Tint,
				Lift:        opts.Lift,
				Gamma:       opts.Gamma,
				Gain:        opts.Gain,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "graded %s (%dx%d px, preset=%s, lut=%d^3) -> %s\n",
					applyIn, b.Dx(), b.Dy(), preset, lut.Size, out)
			})
		}

		switch format {
		case mediatrimsheet.LUTFormatStrip:
			if strings.TrimSpace(out) == "" {
				return clicore.Usagef("lens -format strip needs -o <lut_strip.png>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".png") {
				return clicore.Usagef("-o must end in .png for -format strip, got %q", out)
			}
			lut, err := mediatrimsheet.GenerateColorLUT(opts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			img := lut.StripImage()
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}
			b := img.Bounds()
			doc := LensResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Preset:      string(preset),
				Format:      string(format),
				LUTSize:     lut.Size,
				Width:       b.Dx(),
				Height:      b.Dy(),
				Entries:     len(lut.Data),
				Output:      out,
				Exposure:    opts.Exposure,
				Contrast:    opts.Contrast,
				Saturation:  opts.Saturation,
				Temperature: opts.Temperature,
				Tint:        opts.Tint,
				Lift:        opts.Lift,
				Gamma:       opts.Gamma,
				Gain:        opts.Gain,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s 2D LUT strip (%dx%d px, N=%d) -> %s\n",
					preset, b.Dx(), b.Dy(), lut.Size, out)
			})

		case mediatrimsheet.LUTFormatCube:
			if strings.TrimSpace(out) == "" {
				return clicore.Usagef("lens -format cube needs -o <grade.cube>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".cube") {
				return clicore.Usagef("-o must end in .cube for -format cube, got %q", out)
			}
			lut, err := mediatrimsheet.GenerateColorLUT(opts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, lut.EncodeCube()); err != nil {
				return err
			}
			doc := LensResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Preset:      string(preset),
				Format:      string(format),
				LUTSize:     lut.Size,
				Entries:     len(lut.Data),
				Output:      out,
				Exposure:    opts.Exposure,
				Contrast:    opts.Contrast,
				Saturation:  opts.Saturation,
				Temperature: opts.Temperature,
				Tint:        opts.Tint,
				Lift:        opts.Lift,
				Gamma:       opts.Gamma,
				Gain:        opts.Gain,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s 3D .cube LUT (N=%d, %d entries) -> %s\n",
					preset, lut.Size, len(lut.Data), out)
			})

		case mediatrimsheet.LUTFormatHald:
			if strings.TrimSpace(out) == "" {
				return clicore.Usagef("lens -format hald needs -o <hald.png>")
			}
			if !strings.EqualFold(filepath.Ext(out), ".png") {
				return clicore.Usagef("-o must end in .png for -format hald, got %q", out)
			}
			img, err := mediatrimsheet.GenerateHaldImage(opts, haldLevel)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}
			b := img.Bounds()
			doc := LensResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Preset:      string(preset),
				Format:      string(format),
				HaldLevel:   haldLevel,
				Width:       b.Dx(),
				Height:      b.Dy(),
				Entries:     b.Dx() * b.Dy(),
				Output:      out,
				Exposure:    opts.Exposure,
				Contrast:    opts.Contrast,
				Saturation:  opts.Saturation,
				Temperature: opts.Temperature,
				Tint:        opts.Tint,
				Lift:        opts.Lift,
				Gamma:       opts.Gamma,
				Gain:        opts.Gain,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s Hald-CLUT (level=%d, %dx%d px) -> %s\n",
					preset, haldLevel, b.Dx(), b.Dy(), out)
			})

		case mediatrimsheet.LUTFormatAll:
			if strings.TrimSpace(outDir) == "" {
				return clicore.Usagef("lens -format all needs -out-dir <dir>")
			}
			lut, err := mediatrimsheet.GenerateColorLUT(opts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			haldImg, err := mediatrimsheet.GenerateHaldImage(opts, haldLevel)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fmt.Errorf("create output directory %s: %w", outDir, err)
			}
			stem := string(preset)
			cubePath := filepath.Join(outDir, stem+".cube")
			stripPath := filepath.Join(outDir, stem+"_strip.png")
			haldPath := filepath.Join(outDir, stem+"_hald.png")

			if err := mediaexr.WriteFile(cubePath, lut.EncodeCube()); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(stripPath, lut.StripImage()); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(haldPath, haldImg); err != nil {
				return err
			}
			files := []string{cubePath, stripPath, haldPath}
			doc := LensResult{
				JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "lens", Diagnostics: []diag.Diagnostic{}},
				Preset:      string(preset),
				Format:      string(format),
				LUTSize:     lut.Size,
				HaldLevel:   haldLevel,
				Entries:     len(lut.Data),
				OutDir:      outDir,
				Files:       files,
				Exposure:    opts.Exposure,
				Contrast:    opts.Contrast,
				Saturation:  opts.Saturation,
				Temperature: opts.Temperature,
				Tint:        opts.Tint,
				Lift:        opts.Lift,
				Gamma:       opts.Gamma,
				Gain:        opts.Gain,
			}
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s LUT pack (N=%d, hald=%d) -> %s (%s.cube, %s_strip.png, %s_hald.png)\n",
					preset, lut.Size, haldLevel, outDir, stem, stem, stem)
			})
		}

		return clicore.Usagef("unsupported LUT format %q", format)
	}
}

func parseRGBTriple(raw string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want r,g,b (3 comma-separated numbers), got %q", raw)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return [3]float64{}, fmt.Errorf("invalid channel %d in %q: %w", i, raw, err)
		}
		out[i] = v
	}
	return out, nil
}
