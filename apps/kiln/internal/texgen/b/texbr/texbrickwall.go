package texbr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexbrickwallCommand = &clikit.Command{
	Name:    "texbrickwall",
	Summary: "Synthesize seamless procedural multi-bond brick wall PBR albedo, height, roughness, and mask textures",
	Define:  tbkwDefine,
}

type tbkwResult struct {
	clikit.Result
	mediaexr.TexBrickWallReport
}

func tbkwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		bondStr      string
		modeStr      string
		rows         int
		cols         int
		offset       float64
		mortar       float64
		bevel        float64
		color1       string
		color2       string
		mortarColor  string
		wear         float64
		seed         int64
		out          string
		outHeight    string
		outRoughness string
		outMask      string
		asJSON       bool
		node         tbkwNodeFlags
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexBrickWallWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexBrickWallDim, mediaexr.MaxTexBrickWallDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexBrickWallHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexBrickWallDim, mediaexr.MaxTexBrickWallDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexBrickWallDim, mediaexr.MaxTexBrickWallDim)
	fs.StringVar(&bondStr, "bond", string(mediaexr.DefaultTexBrickWallBond), "masonry `bond` pattern ("+strings.Join(mediaexr.ListTexBrickWallBonds(), ", ")+"), or "+tbkwNodeBond+", Blender's Brick Texture node: running rows staggered every -offset-freq rows and squashed every -squash-freq rows, one map at a time")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexBrickWallMode), "primary PBR output `mode` ("+strings.Join(mediaexr.ListTexBrickWallModes(), ", ")+"; with -bond "+tbkwNodeBond+": "+strings.Join(mediaexr.ListTexBrickModes(), ", ")+", default "+string(mediaexr.DefaultTexBrickMode)+")")
	fs.IntVar(&rows, "rows", mediaexr.DefaultTexBrickWallRows, fmt.Sprintf("brick grid `rows` across Y (%d..%d)", mediaexr.MinTexBrickWallRows, mediaexr.MaxTexBrickWallRows))
	fs.IntVar(&cols, "cols", mediaexr.DefaultTexBrickWallCols, fmt.Sprintf("brick grid `cols` across X (%d..%d)", mediaexr.MinTexBrickWallCols, mediaexr.MaxTexBrickWallCols))
	fs.Float64Var(&offset, "offset", mediaexr.DefaultTexBrickWallOffset, fmt.Sprintf("running bond row stagger `offset` (%g..%g)", mediaexr.MinTexBrickWallOffset, mediaexr.MaxTexBrickWallOffset))
	fs.Float64Var(&mortar, "mortar", mediaexr.DefaultTexBrickWallMortar, fmt.Sprintf("mortar joint `thickness` (%g..%g)", mediaexr.MinTexBrickWallMortar, mediaexr.MaxTexBrickWallMortar))
	fs.Float64Var(&bevel, "bevel", mediaexr.DefaultTexBrickWallBevel, fmt.Sprintf("edge smoothness and `bevel` width (%g..%g)", mediaexr.MinTexBrickWallBevel, mediaexr.MaxTexBrickWallBevel))
	fs.StringVar(&color1, "color1", mediaexr.DefaultTexBrickWallColor1, "primary brick `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediaexr.DefaultTexBrickWallColor2, "secondary brick `#RRGGBB` hex color")
	fs.StringVar(&mortarColor, "mortar-color", mediaexr.DefaultTexBrickWallMortarColor, "mortar joint `#RRGGBB` hex color")
	fs.Float64Var(&wear, "wear", mediaexr.DefaultTexBrickWallWear, fmt.Sprintf("surface chipping and weathering `strength` (%g..%g)", mediaexr.MinTexBrickWallWear, mediaexr.MaxTexBrickWallWear))
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexBrickWallSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion brick-vs-mortar mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	node.define(fs)

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex brickwall takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex brickwall requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if strings.EqualFold(strings.TrimSpace(bondStr), tbkwNodeBond) {
			return tbkwRunNode(a, set, tbkwNodeArgs{
				mode: modeStr, width: width, height: height, cols: cols, rows: rows, offset: offset, mortar: mortar,
				color1: color1, color2: color2, mortarColor: mortarColor, wear: wear, seed: seed, out: out, asJSON: asJSON, node: node,
			})
		}
		for _, name := range tbkwNodeOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -bond %s only", name, tbkwNodeBond)
			}
		}

		bond, err := mediaexr.ParseTexBrickWallBond(bondStr)
		if err != nil {
			return clikit.Usagef("-bond: %v", err)
		}
		mode, err := mediaexr.ParseTexBrickWallMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tbkwCheckIntRange("width", width, mediaexr.MinTexBrickWallDim, mediaexr.MaxTexBrickWallDim); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("height", height, mediaexr.MinTexBrickWallDim, mediaexr.MaxTexBrickWallDim); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("rows", rows, mediaexr.MinTexBrickWallRows, mediaexr.MaxTexBrickWallRows); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("cols", cols, mediaexr.MinTexBrickWallCols, mediaexr.MaxTexBrickWallCols); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("offset", offset, mediaexr.MinTexBrickWallOffset, mediaexr.MaxTexBrickWallOffset); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("mortar", mortar, mediaexr.MinTexBrickWallMortar, mediaexr.MaxTexBrickWallMortar); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("bevel", bevel, mediaexr.MinTexBrickWallBevel, mediaexr.MaxTexBrickWallBevel); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("wear", wear, mediaexr.MinTexBrickWallWear, mediaexr.MaxTexBrickWallWear); err != nil {
			return err
		}

		opts := mediaexr.TexBrickWallOptions{
			Width:        width,
			Height:       height,
			Bond:         bond,
			Mode:         mode,
			Rows:         rows,
			Cols:         cols,
			Offset:       offset,
			Mortar:       mortar,
			Bevel:        bevel,
			Color1:       color1,
			Color2:       color2,
			MortarColor:  mortarColor,
			Wear:         wear,
			Seed:         seed,
			OutHeight:    outHeight,
			OutRoughness: outRoughness,
			OutMask:      outMask,
		}

		report, err := mediaexr.GenerateTexBrickWallFiles(out, opts)
		if err != nil {
			return err
		}

		doc := tbkwResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texbrickwall"},
			TexBrickWallReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, bond=%s, mode=%s, rows=%d, cols=%d, mortar=%.3f, luma=%.4f, seamMAE=%.4f)\n",
				report.Output, report.Width, report.Height, report.Bond, report.Mode,
				report.Rows, report.Cols, report.Mortar, report.MeanLuma, report.SeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbkwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbkwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
