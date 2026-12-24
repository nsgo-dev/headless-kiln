package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmetalCommand = &clikit.Command{
	Name:    "texmetal",
	Summary: "Synthesize seamless procedural brushed, diamond-plate, corrugated, riveted, and hex-mesh industrial metal PBR textures",
	Define:  tmtlDefine,
}

type tmtlResult struct {
	clikit.Result
	mediatexnormal2height.TexMetalReport
}

func tmtlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      int
		wear       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMetalWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMetalHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexnormal2height.DefaultTexMetalPattern), "metal surface `pattern` ("+strings.Join(mediatexnormal2height.ListTexMetalPatterns(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexnormal2height.DefaultTexMetalPreset), "metal alloy color `preset` ("+strings.Join(mediatexnormal2height.ListTexMetalPresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexnormal2height.DefaultTexMetalScale, fmt.Sprintf("integer tile repeat `count` across the texture (%d..%d)", mediatexnormal2height.MinTexMetalScale, mediatexnormal2height.MaxTexMetalScale))
	fs.Float64Var(&wear, "wear", mediatexnormal2height.DefaultTexMetalWear, fmt.Sprintf("patina, rust, grime, and micro-scratch `amount` (%g..%g)", mediatexnormal2height.MinTexMetalWear, mediatexnormal2height.MaxTexMetalWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMetalSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output metal texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex metal takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex metal requires -o <output.png>")
		}

		pattern, err := mediatexnormal2height.ParseTexMetalPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		preset, err := mediatexnormal2height.ParseTexMetalPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := tmtlCheckIntRange("width", width, mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim); err != nil {
			return err
		}
		if err := tmtlCheckIntRange("height", height, mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim); err != nil {
			return err
		}
		if err := tmtlCheckIntRange("scale", scale, mediatexnormal2height.MinTexMetalScale, mediatexnormal2height.MaxTexMetalScale); err != nil {
			return err
		}
		if err := tmtlCheckFloatRange("wear", wear, mediatexnormal2height.MinTexMetalWear, mediatexnormal2height.MaxTexMetalWear); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMetalOptions{
			Width:     width,
			Height:    height,
			Pattern:   pattern,
			Preset:    preset,
			Scale:     scale,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexnormal2height.GenerateTexMetalFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmtlResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texmetal"},
			TexMetalReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
				report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmtlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmtlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
