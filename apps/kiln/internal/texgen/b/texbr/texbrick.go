package texbr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexbrickCommand = &clikit.Command{
	Name:    "texbrick",
	Summary: "Generate 2D-seamless procedural brick, ashlar masonry, height, and mortar textures modeled after Blender's Brick Texture node",
	Define:  tbrkDefine,
}

type tbrkResult struct {
	clikit.Result
	media.TexBrickReport
}

func tbrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr      string
		size         int
		width        int
		height       int
		cols         int
		rows         int
		offset       float64
		offsetFreq   int
		squash       float64
		squashFreq   int
		mortar       float64
		mortarSmooth float64
		bias         float64
		color1       string
		color2       string
		mortarColor  string
		wear         float64
		seed         int64
		out          string
		asJSON       bool
	)

	fs.StringVar(&modeStr, "mode", string(media.DefaultTexBrickMode), "output `mode` ("+strings.Join(media.ListTexBrickModes(), ", ")+")")
	fs.IntVar(&size, "size", media.DefaultTexBrickSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", media.MinTexBrickDim, media.MaxTexBrickDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", media.MinTexBrickDim, media.MaxTexBrickDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", media.MinTexBrickDim, media.MaxTexBrickDim))
	fs.IntVar(&cols, "cols", media.DefaultTexBrickCols, fmt.Sprintf("integer brick `columns` across X (%d..%d)", media.MinTexBrickCols, media.MaxTexBrickCols))
	fs.IntVar(&rows, "rows", media.DefaultTexBrickRows, fmt.Sprintf("integer brick `rows` across Y (%d..%d)", media.MinTexBrickRows, media.MaxTexBrickRows))
	fs.Float64Var(&offset, "offset", media.DefaultTexBrickOffset, fmt.Sprintf("running bond row stagger `offset` (%g..%g)", media.MinTexBrickOffset, media.MaxTexBrickOffset))
	fs.IntVar(&offsetFreq, "offset-freq", media.DefaultTexBrickOffsetFreq, fmt.Sprintf("apply row stagger every `N` rows (%d..%d)", media.MinTexBrickOffsetFreq, media.MaxTexBrickOffsetFreq))
	fs.Float64Var(&squash, "squash", media.DefaultTexBrickSquash, fmt.Sprintf("horizontal brick width `multiplier` on squash rows (%g..%g)", media.MinTexBrickSquash, media.MaxTexBrickSquash))
	fs.IntVar(&squashFreq, "squash-freq", media.DefaultTexBrickSquashFreq, fmt.Sprintf("apply horizontal squash every `N` rows (%d..%d)", media.MinTexBrickSquashFreq, media.MaxTexBrickSquashFreq))
	fs.Float64Var(&mortar, "mortar", media.DefaultTexBrickMortar, fmt.Sprintf("mortar joint `thickness` relative to cell (%g..%g)", media.MinTexBrickMortar, media.MaxTexBrickMortar))
	fs.Float64Var(&mortarSmooth, "mortar-smooth", media.DefaultTexBrickMortarSmooth, fmt.Sprintf("mortar bevel smoothstep `falloff` (%g..%g)", media.MinTexBrickMortarSmooth, media.MaxTexBrickMortarSmooth))
	fs.Float64Var(&bias, "bias", media.DefaultTexBrickBias, fmt.Sprintf("per-brick color `bias` toward -color-1 or -color-2 (%g..%g)", media.MinTexBrickBias, media.MaxTexBrickBias))
	fs.StringVar(&color1, "color-1", media.DefaultTexBrickColor1, "primary brick `#RRGGBB` hex color")
	fs.StringVar(&color2, "color-2", media.DefaultTexBrickColor2, "secondary brick `#RRGGBB` hex color")
	fs.StringVar(&mortarColor, "mortar-color", media.DefaultTexBrickMortarColor, "mortar joint `#RRGGBB` hex color")
	fs.Float64Var(&wear, "wear", media.DefaultTexBrickWear, fmt.Sprintf("periodic micro-grain and edge roughness `amount` (%g..%g)", media.MinTexBrickWear, media.MaxTexBrickWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexBrickSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output brick texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texbrick takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbrick requires -o <output.png>")
		}
		mode, err := media.ParseTexBrickMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		widthSet, heightSet := false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})
		if err := tbrkCheckIntRange("size", size, media.MinTexBrickDim, media.MaxTexBrickDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tbrkCheckIntRange("width", width, media.MinTexBrickDim, media.MaxTexBrickDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tbrkCheckIntRange("height", height, media.MinTexBrickDim, media.MaxTexBrickDim); err != nil {
				return err
			}
			h = height
		}
		if err := tbrkCheckIntRange("cols", cols, media.MinTexBrickCols, media.MaxTexBrickCols); err != nil {
			return err
		}
		if err := tbrkCheckIntRange("rows", rows, media.MinTexBrickRows, media.MaxTexBrickRows); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("offset", offset, media.MinTexBrickOffset, media.MaxTexBrickOffset); err != nil {
			return err
		}
		if err := tbrkCheckIntRange("offset-freq", offsetFreq, media.MinTexBrickOffsetFreq, media.MaxTexBrickOffsetFreq); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("squash", squash, media.MinTexBrickSquash, media.MaxTexBrickSquash); err != nil {
			return err
		}
		if err := tbrkCheckIntRange("squash-freq", squashFreq, media.MinTexBrickSquashFreq, media.MaxTexBrickSquashFreq); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("mortar", mortar, media.MinTexBrickMortar, media.MaxTexBrickMortar); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("mortar-smooth", mortarSmooth, media.MinTexBrickMortarSmooth, media.MaxTexBrickMortarSmooth); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("bias", bias, media.MinTexBrickBias, media.MaxTexBrickBias); err != nil {
			return err
		}
		if err := tbrkCheckFloatRange("wear", wear, media.MinTexBrickWear, media.MaxTexBrickWear); err != nil {
			return err
		}

		opts := media.TexBrickOptions{
			Mode:         mode,
			Width:        w,
			Height:       h,
			Cols:         cols,
			Rows:         rows,
			Offset:       offset,
			OffsetFreq:   offsetFreq,
			Squash:       squash,
			SquashFreq:   squashFreq,
			Mortar:       mortar,
			MortarSmooth: mortarSmooth,
			Bias:         bias,
			Color1:       color1,
			Color2:       color2,
			MortarColor:  mortarColor,
			Wear:         wear,
			Seed:         seed,
		}

		report, err := media.GenerateTexBrickFile(out, opts)
		if err != nil {
			return err
		}

		doc := tbrkResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texbrick"},
			TexBrickReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, grid=%dx%d, mortar=%.3f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Cols, report.Rows,
				report.MortarFraction, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbrkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
