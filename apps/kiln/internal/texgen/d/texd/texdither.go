package texd

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexfoam"
)

var TexditherCommand = &clikit.Command{
	Name:    "texdither",
	Args:    "<input.png>",
	Summary: "Apply error-diffusion or ordered dithering with retro console palettes to a texture",
	Define:  tdthDefine,
}

type tdthResult struct {
	clikit.Result
	mediatexfoam.TexDitherReport
}

func tdthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&method, "method", mediatexfoam.TexDitherMethodFloydSteinberg, "dithering `algorithm`: floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8")
	fs.StringVar(&palette, "palette", mediatexfoam.TexDitherPaletteUniform, "target color `palette`: uniform, 1bit, gameboy, pico8, cga, or c64")
	fs.IntVar(&levels, "levels", 4, "per-channel quantization `levels` when -palette uniform (2..64)")
	fs.Float64Var(&strength, "strength", 1.0, "error diffusion or ordered dither `strength` (0..1)")
	fs.BoolVar(&serpentine, "serpentine", true, "alternate scanline direction on odd rows for error diffusion")
	fs.BoolVar(&alphaDither, "alpha-dither", false, "dither alpha channel to binary 0/255")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texdither takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texdither needs -o for the output file")
		}

		methodNorm := strings.ToLower(strings.TrimSpace(method))
		switch methodNorm {
		case mediatexfoam.TexDitherMethodFloydSteinberg,
			mediatexfoam.TexDitherMethodAtkinson,
			mediatexfoam.TexDitherMethodStucki,
			mediatexfoam.TexDitherMethodSierraLite,
			mediatexfoam.TexDitherMethodBayer4,
			mediatexfoam.TexDitherMethodBayer8:
		default:
			return clikit.Usagef("-method must be floyd-steinberg, atkinson, stucki, sierra-lite, bayer4, or bayer8, got %q", method)
		}

		palNorm := strings.ToLower(strings.TrimSpace(palette))
		switch palNorm {
		case mediatexfoam.TexDitherPaletteUniform,
			mediatexfoam.TexDitherPalette1Bit,
			mediatexfoam.TexDitherPaletteGameBoy,
			mediatexfoam.TexDitherPalettePico8,
			mediatexfoam.TexDitherPaletteCGA,
			mediatexfoam.TexDitherPaletteC64:
		default:
			return clikit.Usagef("-palette must be uniform, 1bit, gameboy, pico8, cga, or c64, got %q", palette)
		}

		if levels < 2 || levels > 64 {
			return clikit.Usagef("-levels must be between 2 and 64, got %d", levels)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
			return clikit.Usagef("-strength must be between 0 and 1, got %v", strength)
		}

		opts := mediatexfoam.DefaultTexDitherOptions()
		opts.Method = methodNorm
		opts.Palette = palNorm
		opts.Levels = levels
		opts.Strength = strength
		opts.Serpentine = serpentine
		opts.AlphaDither = alphaDither

		report, err := mediatexfoam.ApplyTexDitherFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tdthResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texdither"},
			TexDitherReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, method=%s, palette=%s, uniqueColors=%d, meanError=%.4f, serpentine=%t)\n",
				report.Output, report.Width, report.Height, report.Method, report.Palette,
				report.UniqueColors, report.MeanError, report.Serpentine)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
