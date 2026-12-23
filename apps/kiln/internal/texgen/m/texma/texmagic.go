package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexmagicCommand = &clikit.Command{
	Name:    "texmagic",
	Summary: "Generate 2D-seamless iridescent interference, oil-slick, and arcane-energy textures modeled after Blender's Magic Texture node",
	Define:  tmagDefine,
}

type tmagResult struct {
	clikit.Result
	mediatexmagic.TexMagicReport
}

func tmagDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		size       int
		width      int
		height     int
		scale      int
		depth      int
		distortion float64
		zSlice     float64
		colorA     string
		colorB     string
		invert     bool
		out        string
		asJSON     bool
	)

	fs.StringVar(&modeStr, "mode", string(mediatexmagic.DefaultTexMagicMode), "output `mode` ("+strings.Join(mediatexmagic.ListTexMagicModes(), ", ")+")")
	fs.IntVar(&size, "size", mediatexmagic.DefaultTexMagicSize, fmt.Sprintf("square texture `pixels` (%d..%d) when -width or -height is unset", mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("output texture `width` in pixels (%d..%d; defaults to -size)", mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("output texture `height` in pixels (%d..%d; defaults to -size)", mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim))
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexMagicScale, fmt.Sprintf("integer periodic torus `frequency` (%d..%d)", mediatexmagic.MinTexMagicScale, mediatexmagic.MaxTexMagicScale))
	fs.IntVar(&depth, "depth", mediatexmagic.DefaultTexMagicDepth, fmt.Sprintf("trigonometric cascade `depth` (%d..%d)", mediatexmagic.MinTexMagicDepth, mediatexmagic.MaxTexMagicDepth))
	fs.Float64Var(&distortion, "distortion", mediatexmagic.DefaultTexMagicDistortion, fmt.Sprintf("trigonometric cascade `distortion` (%g..%g)", mediatexmagic.MinTexMagicDistortion, mediatexmagic.MaxTexMagicDistortion))
	fs.Float64Var(&zSlice, "z-slice", mediatexmagic.DefaultTexMagicZSlice, "phase `offset` along the Z slice")
	fs.StringVar(&colorA, "color-a", mediatexmagic.DefaultTexMagicColorA, "low-value `#RRGGBB` hex tint for duotone mode")
	fs.StringVar(&colorB, "color-b", mediatexmagic.DefaultTexMagicColorB, "high-value `#RRGGBB` hex tint for duotone mode")
	fs.BoolVar(&invert, "invert", false, "invert output values (1 - v)")
	fs.StringVar(&out, "o", "", "output Magic texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex magic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex magic requires -o <output.png>")
		}
		mode, err := mediatexmagic.ParseTexMagicMode(modeStr)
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
		if err := tmagCheckIntRange("size", size, mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim); err != nil {
			return err
		}
		w := size
		if widthSet {
			if err := tmagCheckIntRange("width", width, mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim); err != nil {
				return err
			}
			w = width
		}
		h := size
		if heightSet {
			if err := tmagCheckIntRange("height", height, mediatexmagic.MinTexMagicDim, mediatexmagic.MaxTexMagicDim); err != nil {
				return err
			}
			h = height
		}
		if err := tmagCheckIntRange("scale", scale, mediatexmagic.MinTexMagicScale, mediatexmagic.MaxTexMagicScale); err != nil {
			return err
		}
		if err := tmagCheckIntRange("depth", depth, mediatexmagic.MinTexMagicDepth, mediatexmagic.MaxTexMagicDepth); err != nil {
			return err
		}
		if err := tmagCheckFloatRange("distortion", distortion, mediatexmagic.MinTexMagicDistortion, mediatexmagic.MaxTexMagicDistortion); err != nil {
			return err
		}
		if math.IsNaN(zSlice) || math.IsInf(zSlice, 0) {
			return clikit.Usagef("-z-slice must be finite, got %v", zSlice)
		}

		opts := mediatexmagic.TexMagicOptions{
			Mode:       mode,
			Width:      w,
			Height:     h,
			Scale:      scale,
			Depth:      depth,
			Distortion: distortion,
			ZSlice:     zSlice,
			Invert:     invert,
			ColorA:     colorA,
			ColorB:     colorB,
		}

		report, err := mediatexmagic.GenerateTexMagicFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmagResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texmagic"},
			TexMagicReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, depth=%d, distortion=%.2f, seam=%.4f/%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale, report.Depth,
				report.Distortion, report.HorizSeamMAE, report.VertSeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmagCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmagCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
