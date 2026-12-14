package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texditherCommand = &command{
	name:    "texdither",
	args:    "<input.png>",
	summary: "Apply error-diffusion or ordered dithering with retro console palettes to a texture",
	define:  tdthDefine,
}

type tdthResult struct {
	result
	media.TexDitherReport
}

func tdthDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		method      string
		palette     string
		levels      int
		strength    float64
		serpentine  bool
		alphaDither bool
		out         string
		asJSON      bool
	)
	fs.StringVar(&method, "method", media.TexDitherMethodFloydSteinberg, "dithering `algorithm`: floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8")
	fs.StringVar(&palette, "palette", media.TexDitherPaletteUniform, "target color `palette`: uniform, 1bit, gameboy, pico8, cga, or c64")
	fs.IntVar(&levels, "levels", 4, "per-channel quantization `levels` when -palette uniform (2..64)")
	fs.Float64Var(&strength, "strength", 1.0, "error diffusion or ordered dither `strength` (0..1)")
	fs.BoolVar(&serpentine, "serpentine", true, "alternate scanline direction on odd rows for error diffusion")
	fs.BoolVar(&alphaDither, "alpha-dither", false, "dither alpha channel to binary 0/255")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texdither takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texdither needs -o for the output file")
		}

		methodNorm := strings.ToLower(strings.TrimSpace(method))
		switch methodNorm {
		case media.TexDitherMethodFloydSteinberg,
			media.TexDitherMethodAtkinson,
			media.TexDitherMethodStucki,
			media.TexDitherMethodSierraLite,
			media.TexDitherMethodBayer4,
			media.TexDitherMethodBayer8:
		default:
			return usagef("-method must be floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8, got %q", method)
		}

		palNorm := strings.ToLower(strings.TrimSpace(palette))
		switch palNorm {
		case media.TexDitherPaletteUniform,
			media.TexDitherPalette1Bit,
			media.TexDitherPaletteGameBoy,
			media.TexDitherPalettePico8,
			media.TexDitherPaletteCGA,
			media.TexDitherPaletteC64:
		default:
			return usagef("-palette must be uniform, 1bit, gameboy, pico8, cga, or c64, got %q", palette)
		}

		if levels < 2 || levels > 64 {
			return usagef("-levels must be between 2 and 64, got %d", levels)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return usagef("-strength must be between 0 and 1, got %v", strength)
		}

		opts := media.DefaultTexDitherOptions()
		opts.Method = methodNorm
		opts.Palette = palNorm
		opts.Levels = levels
		opts.Strength = strength
		opts.Serpentine = serpentine
		opts.AlphaDither = alphaDither

		report, err := media.ApplyTexDitherFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tdthResult{
			result:          result{Version: jsonVersion, Command: "texdither"},
			TexDitherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, method=%s, palette=%s, uniqueColors=%d, meanError=%.4f, serpentine=%t)\n",
				report.Output, report.Width, report.Height, report.Method, report.Palette,
				report.UniqueColors, report.MeanError, report.Serpentine)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
