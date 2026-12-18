package texbr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexbrickwallCommand = &clikit.Command{
	Name:    "texbrickwall",
	Summary: "Synthesize seamless procedural multi-bond brick wall PBR albedo, height, roughness, and mask textures",
	Define:  tbkwDefine,
}

type tbkwResult struct {
	clikit.Result
	media.TexBrickWallReport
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
	)

	fs.IntVar(&width, "width", media.DefaultTexBrickWallWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexBrickWallDim, media.MaxTexBrickWallDim))
	fs.IntVar(&height, "height", media.DefaultTexBrickWallHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexBrickWallDim, media.MaxTexBrickWallDim))
	fs.StringVar(&bondStr, "bond", string(media.DefaultTexBrickWallBond), "masonry `bond` pattern ("+strings.Join(media.ListTexBrickWallBonds(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexBrickWallMode), "primary PBR output `mode` ("+strings.Join(media.ListTexBrickWallModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexBrickWallRows, fmt.Sprintf("brick grid `rows` across Y (%d..%d)", media.MinTexBrickWallRows, media.MaxTexBrickWallRows))
	fs.IntVar(&cols, "cols", media.DefaultTexBrickWallCols, fmt.Sprintf("brick grid `cols` across X (%d..%d)", media.MinTexBrickWallCols, media.MaxTexBrickWallCols))
	fs.Float64Var(&offset, "offset", media.DefaultTexBrickWallOffset, fmt.Sprintf("running bond row stagger `offset` (%g..%g)", media.MinTexBrickWallOffset, media.MaxTexBrickWallOffset))
	fs.Float64Var(&mortar, "mortar", media.DefaultTexBrickWallMortar, fmt.Sprintf("mortar joint `thickness` (%g..%g)", media.MinTexBrickWallMortar, media.MaxTexBrickWallMortar))
	fs.Float64Var(&bevel, "bevel", media.DefaultTexBrickWallBevel, fmt.Sprintf("edge smoothness and `bevel` width (%g..%g)", media.MinTexBrickWallBevel, media.MaxTexBrickWallBevel))
	fs.StringVar(&color1, "color1", media.DefaultTexBrickWallColor1, "primary brick `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", media.DefaultTexBrickWallColor2, "secondary brick `#RRGGBB` hex color")
	fs.StringVar(&mortarColor, "mortar-color", media.DefaultTexBrickWallMortarColor, "mortar joint `#RRGGBB` hex color")
	fs.Float64Var(&wear, "wear", media.DefaultTexBrickWallWear, fmt.Sprintf("surface chipping and weathering `strength` (%g..%g)", media.MinTexBrickWallWear, media.MaxTexBrickWallWear))
	fs.Int64Var(&seed, "seed", media.DefaultTexBrickWallSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional companion heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional companion brick-vs-mortar mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texbrickwall takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbrickwall requires -o <output.png>")
		}

		bond, err := media.ParseTexBrickWallBond(bondStr)
		if err != nil {
			return clikit.Usagef("-bond: %v", err)
		}
		mode, err := media.ParseTexBrickWallMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tbkwCheckIntRange("width", width, media.MinTexBrickWallDim, media.MaxTexBrickWallDim); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("height", height, media.MinTexBrickWallDim, media.MaxTexBrickWallDim); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("rows", rows, media.MinTexBrickWallRows, media.MaxTexBrickWallRows); err != nil {
			return err
		}
		if err := tbkwCheckIntRange("cols", cols, media.MinTexBrickWallCols, media.MaxTexBrickWallCols); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("offset", offset, media.MinTexBrickWallOffset, media.MaxTexBrickWallOffset); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("mortar", mortar, media.MinTexBrickWallMortar, media.MaxTexBrickWallMortar); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("bevel", bevel, media.MinTexBrickWallBevel, media.MaxTexBrickWallBevel); err != nil {
			return err
		}
		if err := tbkwCheckFloatRange("wear", wear, media.MinTexBrickWallWear, media.MaxTexBrickWallWear); err != nil {
			return err
		}

		opts := media.TexBrickWallOptions{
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

		report, err := media.GenerateTexBrickWallFiles(out, opts)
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
