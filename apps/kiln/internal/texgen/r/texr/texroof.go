package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexroofCommand = &clikit.Command{
	Name:    "texroof",
	Summary: "Synthesize seamless procedural terracotta, slate, thatch, and standing-seam metal roof PBR textures",
	Define:  trofDefine,
}

type trofResult struct {
	clikit.Result
	media.TexRoofReport
}

func trofDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		presetStr string
		cols      int
		rows      int
		moss      float64
		wear      float64
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", media.DefaultTexRoofWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexRoofDim, media.MaxTexRoofDim))
	fs.IntVar(&height, "height", media.DefaultTexRoofHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexRoofDim, media.MaxTexRoofDim))
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexRoofMode), "roofing geometry `mode` ("+strings.Join(media.ListTexRoofModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(media.DefaultTexRoofPreset), "material color `preset` ("+strings.Join(media.ListTexRoofPresets(), ", ")+")")
	fs.IntVar(&cols, "cols", media.DefaultTexRoofCols, fmt.Sprintf("tile or panel `columns` across X (%d..%d)", media.MinTexRoofCols, media.MaxTexRoofCols))
	fs.IntVar(&rows, "rows", media.DefaultTexRoofRows, fmt.Sprintf("tile or eaves `rows` across Y (%d..%d)", media.MinTexRoofRows, media.MaxTexRoofRows))
	fs.Float64Var(&moss, "moss", media.DefaultTexRoofMoss, fmt.Sprintf("mossy lichen seam `coverage` (%g..%g)", media.MinTexRoofMoss, media.MaxTexRoofMoss))
	fs.Float64Var(&wear, "wear", media.DefaultTexRoofWear, fmt.Sprintf("per-tile tonal aging, soot, and edge chipping `wear` (%g..%g)", media.MinTexRoofWear, media.MaxTexRoofWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexRoofSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output roof texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texroof takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texroof requires -o <output.png>")
		}

		mode, err := media.ParseTexRoofMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := media.ParseTexRoofPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := trofCheckIntRange("width", width, media.MinTexRoofDim, media.MaxTexRoofDim); err != nil {
			return err
		}
		if err := trofCheckIntRange("height", height, media.MinTexRoofDim, media.MaxTexRoofDim); err != nil {
			return err
		}
		if err := trofCheckIntRange("cols", cols, media.MinTexRoofCols, media.MaxTexRoofCols); err != nil {
			return err
		}
		if err := trofCheckIntRange("rows", rows, media.MinTexRoofRows, media.MaxTexRoofRows); err != nil {
			return err
		}
		if err := trofCheckFloatRange("moss", moss, media.MinTexRoofMoss, media.MaxTexRoofMoss); err != nil {
			return err
		}
		if err := trofCheckFloatRange("wear", wear, media.MinTexRoofWear, media.MaxTexRoofWear); err != nil {
			return err
		}

		opts := media.TexRoofOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Preset:    preset,
			Cols:      cols,
			Rows:      rows,
			Moss:      moss,
			Wear:      wear,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexRoofFile(out, opts)
		if err != nil {
			return err
		}

		doc := trofResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texroof"},
			TexRoofReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, grid=%dx%d, heightmap=%v, luma=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset,
				report.Cols, report.Rows, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trofCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trofCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
