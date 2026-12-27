package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmetalplateCommand = &clikit.Command{
	Name:    "texmetalplate",
	Summary: "Synthesize seamless procedural industrial treadplate, riveted armor, sci-fi hull panels, corrugated metal, and walkway grate PBR textures",
	Define:  tmtpDefine,
}

type tmtpResult struct {
	clikit.Result
	mediacore.TexMetalPlateReport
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
		tint         string
		scale        int
		wear         float64
		asJSON       bool
	)

	fs.StringVar(&patternStr, "pattern", string(mediacore.DefaultTexMetalPlatePattern), "metal plate `pattern` ("+strings.Join(mediacore.ListTexMetalPlatePatterns(), ", ")+"), or an alloy surface tinted by -tint and weathered by -wear: brushed (anisotropic streaks), diamond-plate (raised diamond tread bars), zinc-corrugated (spangled corrugated ribs), riveted-hull (staggered armour panels with corner rivets) or hex-mesh (perforated hexagonal grating); kiln gen tex diamond is the full version of treadplate and diamond-plate, kiln gen tex corrugated of corrugated and zinc-corrugated and kiln gen tex scifi of scifi, all with normal maps, and kiln gen tex weldedseam makes welded and riveted hull plates")
	fs.StringVar(&modeStr, "mode", string(mediacore.DefaultTexMetalPlateMode), "primary output `mode` ("+strings.Join(mediacore.ListTexMetalPlateModes(), ", ")+"; albedo or height with the alloy patterns)")
	fs.IntVar(&width, "width", mediacore.DefaultTexMetalPlateWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediacore.MinTexMetalPlateDim, mediacore.MaxTexMetalPlateDim))
	fs.IntVar(&height, "height", mediacore.DefaultTexMetalPlateHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediacore.MinTexMetalPlateDim, mediacore.MaxTexMetalPlateDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediacore.MinTexMetalPlateDim, mediacore.MaxTexMetalPlateDim)
	fs.IntVar(&rows, "rows", mediacore.DefaultTexMetalPlateRows, fmt.Sprintf("integer panel/pattern `rows` across Y (%d..%d)", mediacore.MinTexMetalPlateGrid, mediacore.MaxTexMetalPlateGrid))
	fs.IntVar(&cols, "cols", mediacore.DefaultTexMetalPlateCols, fmt.Sprintf("integer panel/pattern `columns` across X (%d..%d)", mediacore.MinTexMetalPlateGrid, mediacore.MaxTexMetalPlateGrid))
	fs.Float64Var(&seam, "seam", mediacore.DefaultTexMetalPlateSeam, fmt.Sprintf("panel seam groove `width` (%g..%g)", mediacore.MinTexMetalPlateSeam, mediacore.MaxTexMetalPlateSeam))
	fs.BoolVar(&rivets, "rivets", false, "add raised perimeter dome rivets (defaults to true when -pattern riveted)")
	fs.Float64Var(&rust, "rust", mediacore.DefaultTexMetalPlateRust, fmt.Sprintf("oxidation and rust weathering `amount` (%g..%g)", mediacore.MinTexMetalPlateRust, mediacore.MaxTexMetalPlateRust))
	fs.Float64Var(&scratches, "scratches", mediacore.DefaultTexMetalPlateScratches, fmt.Sprintf("brushed metal and micro-scratch wear `intensity` (%g..%g)", mediacore.MinTexMetalPlateScratches, mediacore.MaxTexMetalPlateScratches))
	fs.StringVar(&baseColor, "base-color", mediacore.DefaultTexMetalPlateBaseColor, "base metallic `#RRGGBB` hex color")
	fs.StringVar(&rustColor, "rust-color", mediacore.DefaultTexMetalPlateRustColor, "rust oxidation `#RRGGBB` hex color")
	fs.Int64Var(&seed, "seed", mediacore.DefaultTexMetalPlateSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional grayscale roughness PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional grayscale metallic mask PNG `file`")
	fs.StringVar(&tint, "tint", string(mediatexnormal2height.DefaultTexMetalPreset), "with the alloy patterns, metal alloy colour `preset` ("+strings.Join(mediatexnormal2height.ListTexMetalPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexnormal2height.DefaultTexMetalScale, fmt.Sprintf("with the alloy patterns, integer tile repeat `count` across the texture (%d..%d)", mediatexnormal2height.MinTexMetalScale, mediatexnormal2height.MaxTexMetalScale))
	fs.Float64Var(&wear, "wear", mediatexnormal2height.DefaultTexMetalWear, fmt.Sprintf("with the alloy patterns, patina, rust, grime, and micro-scratch `amount` (%g..%g)", mediatexnormal2height.MinTexMetalWear, mediatexnormal2height.MaxTexMetalWear))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex metalplate takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex metalplate requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if key := strings.ToLower(strings.TrimSpace(patternStr)); tmtpAlloyPatterns[key] != "" {
			return tmtlRun(a, set, tmtpAlloyArgs{
				pattern: key, mode: strings.ToLower(strings.TrimSpace(modeStr)), tint: tint, out: out,
				width: width, height: height, scale: scale, wear: wear, seed: seed, asJSON: asJSON,
			})
		}
		for _, name := range tmtpAlloyOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -pattern %s only", name, strings.Join(tmtpAlloyNames, ", "))
			}
		}

		pattern, err := mediacore.ParseTexMetalPlatePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v, or %s", err, strings.Join(tmtpAlloyNames, ", "))
		}
		mode, err := mediacore.ParseTexMetalPlateMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		if err := tmtpCheckIntRange("width", width, mediacore.MinTexMetalPlateDim, mediacore.MaxTexMetalPlateDim); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("height", height, mediacore.MinTexMetalPlateDim, mediacore.MaxTexMetalPlateDim); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("rows", rows, mediacore.MinTexMetalPlateGrid, mediacore.MaxTexMetalPlateGrid); err != nil {
			return err
		}
		if err := tmtpCheckIntRange("cols", cols, mediacore.MinTexMetalPlateGrid, mediacore.MaxTexMetalPlateGrid); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("seam", seam, mediacore.MinTexMetalPlateSeam, mediacore.MaxTexMetalPlateSeam); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("rust", rust, mediacore.MinTexMetalPlateRust, mediacore.MaxTexMetalPlateRust); err != nil {
			return err
		}
		if err := tmtpCheckFloatRange("scratches", scratches, mediacore.MinTexMetalPlateScratches, mediacore.MaxTexMetalPlateScratches); err != nil {
			return err
		}

		rivetsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "rivets" {
				rivetsSet = true
			}
		})
		if !rivetsSet {
			rivets = pattern == mediacore.TexMetalPlateRiveted
		}

		opts := mediacore.TexMetalPlateOptions{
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
		aux := mediacore.TexMetalPlateAuxPaths{
			Height:    strings.TrimSpace(outHeight),
			Roughness: strings.TrimSpace(outRoughness),
			Metallic:  strings.TrimSpace(outMetallic),
		}

		report, err := mediacore.GenerateTexMetalPlateFile(out, opts, aux)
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
