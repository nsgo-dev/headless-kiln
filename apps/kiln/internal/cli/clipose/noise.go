package clipose

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// noiseCommand synthesizes seamless tileable procedural game shader noise textures and 4-channel RGBA masks.
var NoiseCommand = &cliassemble2.Command{
	Name:    "noise",
	Summary: "Generate seamless tileable procedural game shader noise textures and 4-channel RGBA masks",
	Define:  defineNoise,
}

type NoiseResult struct {
	clicore.JSONResult
	Type     string   `json:"type,omitempty"`
	PackRGBA []string `json:"packRGBA,omitempty"`
	Size     int      `json:"size"`
	Scale    int      `json:"scale"`
	Octaves  int      `json:"octaves"`
	Seed     int64    `json:"seed"`
	Invert   bool     `json:"invert"`
	Contrast float64  `json:"contrast"`
	BitDepth int      `json:"bitDepth"`
	Channels int      `json:"channels"`
	Output   string   `json:"output"`
}

func defineNoise(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		noiseType string
		packRGBA  string
		out       string
		size      int
		scale     int
		octaves   int
		seed      int64
		invert    bool
		contrast  float64
		bitDepth  int
		asJSON    bool
	)

	fs.StringVar(&noiseType, "type", string(mediatrimsheet.DefaultNoiseType),
		fmt.Sprintf("seamless tileable noise `pattern`: %s", strings.Join(mediatrimsheet.NoiseTypes(), ", ")))
	fs.StringVar(&packRGBA, "pack-rgba", "",
		"pack 4 seamless noise patterns into R,G,B,A of one RGBA PNG, e.g. `fbm,voronoi,ridged,curl`")
	fs.StringVar(&out, "o", "", "output `.png` file (required)")
	fs.IntVar(&size, "size", mediatrimsheet.DefaultNoiseSize,
		fmt.Sprintf("square texture resolution in `pixels` (%d-%d)", mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize))
	fs.IntVar(&scale, "scale", mediatrimsheet.DefaultNoiseScale,
		fmt.Sprintf("integer tiling frequency `N` for exact seamless wrap (%d-%d)", mediatrimsheet.MinNoiseScale, mediatrimsheet.MaxNoiseScale))
	fs.IntVar(&octaves, "octaves", mediatrimsheet.DefaultNoiseOctaves,
		fmt.Sprintf("octave count `N` for multi-octave patterns (%d-%d)", mediatrimsheet.MinNoiseOctaves, mediatrimsheet.MaxNoiseOctaves))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultNoiseSeed, "deterministic integer `seed`")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - v)")
	fs.Float64Var(&contrast, "contrast", mediatrimsheet.DefaultNoiseContrast, "contrast `multiplier` around 0.5 (> 0)")
	fs.IntVar(&bitDepth, "bit-depth", mediatrimsheet.DefaultNoiseBitDepth, "PNG bit depth `N`: 8 or 16")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("noise takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("noise needs -o <noise.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
			return clicore.Usagef("-contrast must be > 0, got %v", contrast)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return clicore.Usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}

		opts := mediatrimsheet.NoiseOptions{
			Size:     size,
			Scale:    scale,
			Octaves:  octaves,
			Seed:     seed,
			Invert:   invert,
			Contrast: contrast,
			BitDepth: bitDepth,
		}

		if strings.TrimSpace(packRGBA) != "" {
			pack, err := mediatrimsheet.ParsePackRGBA(packRGBA)
			if err != nil {
				return clicore.Usagef("-pack-rgba: %v", err)
			}
			opts.PackRGBA = pack
		} else {
			nt, err := mediatrimsheet.ParseNoiseType(noiseType)
			if err != nil {
				return clicore.Usagef("-type: %v", err)
			}
			opts.Type = nt
		}

		res, err := mediatrimsheet.GenerateNoise(opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		if err := climesh.WritePNGFile(out, res.Image); err != nil {
			return err
		}

		var packNames []string
		if len(res.PackRGBA) > 0 {
			packNames = make([]string, len(res.PackRGBA))
			for i, nt := range res.PackRGBA {
				packNames[i] = string(nt)
			}
		}

		doc := NoiseResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "noise",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:     string(res.Type),
			PackRGBA: packNames,
			Size:     res.Size,
			Scale:    res.Scale,
			Octaves:  res.Octaves,
			Seed:     res.Seed,
			Invert:   res.Invert,
			Contrast: res.Contrast,
			BitDepth: res.BitDepth,
			Channels: res.Channels,
			Output:   out,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if len(packNames) > 0 {
				fmt.Fprintf(w, "generated packed RGBA noise [%s] (%dx%d px, %d-bit, scale=%d, octaves=%d, seed=%d) -> %s\n",
					strings.Join(packNames, ","), res.Size, res.Size, res.BitDepth, res.Scale, res.Octaves, res.Seed, out)
				return
			}
			fmt.Fprintf(w, "generated %s noise (%dx%d px, %dch, %d-bit, scale=%d, octaves=%d, seed=%d) -> %s\n",
				res.Type, res.Size, res.Size, res.Channels, res.BitDepth, res.Scale, res.Octaves, res.Seed, out)
		})
	}
}
