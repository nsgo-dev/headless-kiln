package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexmetalplateCommand = &clikit.Command{
	Name:    "texmetalplate",
	Summary: "Synthesize seamless procedural industrial treadplate, riveted armor, sci-fi hull panels, corrugated metal, and walkway grate PBR textures",
	Define:  tmtpDefine,
}

type tmtpResult struct {
	clikit.Result
	media.TexMetalPlateReport
}

func tmtpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		patternStr   string
		modeStr      string
		width        int
		height       int
		rows         int
		cols         int
		seam         float64
		rivets       bool
		rust         float64
		scratches    float64
		baseColor    string
		rustColor    string
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMetallic  string
		asJSON       bool
	)

	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexMetalPlatePattern), "metal plate `pattern` ("+strings.Join(media.ListTexMetalPlatePatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexMetalPlateMode), "primary output `mode` ("+strings.Join(media.ListTexMetalPlateModes(), ", ")+")")
	fs.IntVar(&width, "width", media.DefaultTexMetalPlateWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexMetalPlateDim, media.MaxTexMetalPlateDim))
	fs.IntVar(&height, "height", media.DefaultTexMetalPlateHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexMetalPlateDim, media.MaxTexMetalPlateDim))
	fs.IntVar(&rows, "rows", media.DefaultTexMetalPlateRows, fmt.Sprintf("integer panel/pattern `rows` across Y (%d..%d)", media.MinTexMetalPlateGrid, media.MaxTexMetalPlateGrid))
	fs.IntVar(&cols, "cols", media.DefaultTexMetalPlateCols, fmt.Sprintf("integer panel/pattern `columns` across X (%d..%d)", media.MinTexMetalPlateGrid, media.MaxTexMetalPlateGrid))
	fs.Float64Var(&seam, "seam", media.DefaultTexMetalPlateSeam, fmt.Sprintf("panel seam groove `width` (%g..%g)", media.MinTexMetalPlateSeam, media.MaxTexMetalPlateSeam))
	fs.BoolVar(&rivets, "rivets", false, "add raised perimeter dome rivets (defaults to true when -pattern riveted)")
	fs.Float64Var(&rust, "rust", media.DefaultTexMetalPlateRust, fmt.Sprintf("oxidation and rust weathering `amount` (%g..%g)", media.MinTexMetalPlateRust, media.MaxTexMetalPlateRust))
	fs.Float64Var(&scratches, "scratches", media.DefaultTexMetalPlateScratches, fmt.Sprintf("brushed metal and micro-scratch wear `intensity` (%g..%g)", media.MinTexMetalPlateScratches, media.MaxTexMetalPlateScratches))
	fs.StringVar(&baseColor, "base-color", media.DefaultTexMetalPlateBaseColor, "base metallic `#RRGGBB` hex color")
	fs.StringVar(&rustColor, "rust-color", media.DefaultTexMetalPlateRustColor, "rust oxidation `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", media.DefaultTexMetalPlateSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional grayscale roughness PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional grayscale metallic mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmetalplate takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texmetalplate requires -o <output.png>")
		}

		pattern, err := media.ParseTexMetalPlatePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexMetalPlateMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		if err := tmtpCheckIntRange("width", width, media.MinTexMetalPlateDim, media.MaxTexMetalPlateDim); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("height", height, media.MinTexMetalPlateDim, media.MaxTexMetalPlateDim); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("rows", rows, media.MinTexMetalPlateGrid, media.MaxTexMetalPlateGrid); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("cols", cols, media.MinTexMetalPlateGrid, media.MaxTexMetalPlateGrid); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("seam", seam, media.MinTexMetalPlateSeam, media.MaxTexMetalPlateSeam); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("rust", rust, media.MinTexMetalPlateRust, media.MaxTexMetalPlateRust); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("scratches", scratches, media.MinTexMetalPlateScratches, media.MaxTexMetalPlateScratches); err != nil {
			return err
		}

		rivetsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "rivets" {
				rivetsSet = true
			}
		})
		if !rivetsSet {
			rivets = pattern == media.TexMetalPlateRiveted
		}

		opts := media.TexMetalPlateOptions{
			Pattern:    pattern,
			Mode:       mode,
			Width:      width,
			Height:     height,
			Rows:       rows,
			Cols:       cols,
			Seam:       seam,
			SeamSet:    true,
			Rivets:     rivets,
			RivetsSet:  true,
			Rust:       rust,
			RustSet:    true,
			Scratches:  scratches,
			ScratchSet: true,
			BaseColor:  baseColor,
			RustColor:  rustColor,
			Seed:       seed,
		}
		aux := media.TexMetalPlateAuxPaths{
			Height:    strings.TrimSpace(outHeight),
			Roughness: strings.TrimSpace(outRoughness),
			Metallic:  strings.TrimSpace(outMetallic),
		}

		report, err := media.GenerateTexMetalPlateFile(out, opts, aux)
		if err != nil {
			return err
		}

		doc := tmtpResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texmetalplate"},
			TexMetalPlateReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, grid=%dx%d, rust=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode, report.Cols, report.Rows,
				report.RustFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmtpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmtpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
