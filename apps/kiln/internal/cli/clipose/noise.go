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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// NoiseCommand, kiln gen tex noise, synthesizes seamless tileable procedural game shader noise textures and 4-channel RGBA masks.
var NoiseCommand = &cliassemble2.Command{
	Name:    "noise",
	Summary: "Generate a seamless noise texture in one of 20 patterns, gray or in color, among them Perlin fBm, ridged, billow, domain-warped and three-channel RGB noise, or 4 patterns packed into one RGBA mask",
	Define:  defineNoise,
}

type NoiseResult struct {
	clicore.JSONResult
	Type     string   `json:"type,omitempty"`
	PackRGBA []string `json:"packRGBA,omitempty"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Scale    int      `json:"scale"`
	Octaves  int      `json:"octaves"`
	Seed     int64    `json:"seed"`
	Invert   bool     `json:"invert"`
	Contrast float64  `json:"contrast"`
	BitDepth int      `json:"bitDepth"`
	Channels int      `json:"channels"`
	Output   string   `json:"output"`

	Lacunarity   int     `json:"lacunarity"`
	Gain         float64 `json:"gain"`
	Color1       string  `json:"color1,omitempty"`
	Color2       string  `json:"color2,omitempty"`
	MeanLuma     float64 `json:"meanLuma"`
	HorizSeamMAE float64 `json:"horizSeamMAE"`
	VertSeamMAE  float64 `json:"vertSeamMAE"`
}

func defineNoise(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		noiseType string
		packRGBA  string
		out       string
		width     int
		height    int
		scale     int
		octaves   int
		seed      int64
		invert    bool
		contrast  float64
		bitDepth  int
		asJSON    bool

		lacunarity     int
		gain           float64
		color1, color2 string
	)

	fs.StringVar(&noiseType, "type", string(mediatrimsheet.DefaultNoiseType),
		fmt.Sprintf("seamless tileable noise `pattern`: %s", strings.Join(mediatrimsheet.NoiseTypes(), ", ")))
	fs.StringVar(&packRGBA, "pack-rgba", "",
		"pack 4 seamless noise patterns into R,G,B,A of one RGBA PNG, e.g. `fbm,voronoi,ridged,curl`")
	fs.StringVar(&out, "o", "", "output `.png` file (required)")
	fs.IntVar(&width, "width", mediatrimsheet.DefaultNoiseSize, fmt.Sprintf("texture width in `pixels` (%d-%d)", mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultNoiseSize, fmt.Sprintf("texture height in `pixels` (%d-%d)", mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize)
	fs.IntVar(&scale, "scale", mediatrimsheet.DefaultNoiseScale,
		fmt.Sprintf("integer tiling frequency `N` for exact seamless wrap (%d-%d)", mediatrimsheet.MinNoiseScale, mediatrimsheet.MaxNoiseScale))
	fs.IntVar(&octaves, "octaves", mediatrimsheet.DefaultNoiseOctaves,
		fmt.Sprintf("octave count `N` for multi-octave patterns (%d-%d)", mediatrimsheet.MinNoiseOctaves, mediatrimsheet.MaxNoiseOctaves))
	fs.IntVar(&lacunarity, "lacunarity", mediatrimsheet.DefaultNoiseLacunarity,
		fmt.Sprintf("frequency `multiplier` per octave of the multi-octave patterns (%d-%d)", mediatrimsheet.MinNoiseLacunarity, mediatrimsheet.MaxNoiseLacunarity))
	fs.Float64Var(&gain, "gain", mediatrimsheet.DefaultNoiseGain,
		fmt.Sprintf("strength `multiplier` per octave of the multi-octave patterns (%g-%g), higher being rougher", mediatrimsheet.MinNoiseGain, mediatrimsheet.MaxNoiseGain))
	fs.StringVar(&color1, "color1", "", "hex `color` of the darkest value, for a color image (default #000000 when -color2 is set)")
	fs.StringVar(&color2, "color2", "", "hex `color` of the brightest value, for a color image (default #ffffff when -color1 is set)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultNoiseSeed, "deterministic integer `seed`")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - v)")
	fs.Float64Var(&contrast, "contrast", mediatrimsheet.DefaultNoiseContrast, "contrast `multiplier` around 0.5 (> 0)")
	fs.IntVar(&bitDepth, "bit-depth", mediatrimsheet.DefaultNoiseBitDepth, "PNG bit depth `N`: 8 or 16")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a.KitIO(), fs, "type", tprlVariant)
	fs.Lookup("type").Usage += "; kiln gen tex voronoi, checker, gradient, caustic and wave have more controls for voronoi, checker, radial-gradient, caustics and wood-rings"

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clicore.Usagef("gen tex noise takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("gen tex noise needs -o <noise.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		// GenerateNoise takes 0 for the default, which a flag given as 0 does not ask for.
		for _, r := range []struct {
			name          string
			value, lo, hi float64
		}{
			{"width", float64(width), mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize},
			{"height", float64(height), mediatrimsheet.MinNoiseSize, mediatrimsheet.MaxNoiseSize},
			{"scale", float64(scale), mediatrimsheet.MinNoiseScale, mediatrimsheet.MaxNoiseScale},
			{"octaves", float64(octaves), mediatrimsheet.MinNoiseOctaves, mediatrimsheet.MaxNoiseOctaves},
			{"lacunarity", float64(lacunarity), mediatrimsheet.MinNoiseLacunarity, mediatrimsheet.MaxNoiseLacunarity},
			{"gain", gain, mediatrimsheet.MinNoiseGain, mediatrimsheet.MaxNoiseGain},
		} {
			if !(r.value >= r.lo && r.value <= r.hi) {
				return clicore.Usagef("-%s must be between %g and %g, got %g", r.name, r.lo, r.hi, r.value)
			}
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
			return clicore.Usagef("-contrast must be > 0, got %v", contrast)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return clicore.Usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}

		opts := mediatrimsheet.NoiseOptions{
			Width:    width,
			Height:   height,
			Scale:    scale,
			Octaves:  octaves,
			Seed:     seed,
			Invert:   invert,
			Contrast: contrast,
			BitDepth: bitDepth,

			Lacunarity: lacunarity,
			Gain:       gain,
			ColorLow:   color1,
			ColorHigh:  color2,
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
				return clicore.Usagef("-type: %v; it also takes %s", err, strings.Join(tprlVariant.Values, ", "))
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
			Width:    res.Width,
			Height:   res.Height,
			Scale:    res.Scale,
			Octaves:  res.Octaves,
			Seed:     res.Seed,
			Invert:   res.Invert,
			Contrast: res.Contrast,
			BitDepth: res.BitDepth,
			Channels: res.Channels,
			Output:   out,

			Lacunarity:   res.Lacunarity,
			Gain:         res.Gain,
			Color1:       res.ColorLow,
			Color2:       res.ColorHigh,
			MeanLuma:     res.MeanLuma,
			HorizSeamMAE: res.HorizSeamMAE,
			VertSeamMAE:  res.VertSeamMAE,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if len(packNames) > 0 {
				fmt.Fprintf(w, "generated packed RGBA noise [%s] (%dx%d px, %d-bit, scale=%d, octaves=%d, seed=%d) -> %s\n",
					strings.Join(packNames, ","), res.Width, res.Height, res.BitDepth, res.Scale, res.Octaves, res.Seed, out)
				return
			}
			fmt.Fprintf(w, "generated %s noise (%dx%d px, %dch, %d-bit, scale=%d, octaves=%d, seed=%d) -> %s\n",
				res.Type, res.Width, res.Height, res.Channels, res.BitDepth, res.Scale, res.Octaves, res.Seed, out)
		})
	}
}
