package texr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
)

var TexroofCommand = &clikit.Command{
	Name:    "texroof",
	Summary: "Synthesize seamless procedural terracotta, slate, thatch, and standing-seam metal roof PBR textures",
	Define:  trofDefine,
}

type trofResult struct {
	clikit.Result
	mediatexsandstone.TexRoofReport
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

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexRoofWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexRoofHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim)
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexRoofMode), "roofing geometry `mode` ("+strings.Join(mediatexsandstone.ListTexRoofModes(), ", ")+")")
	fs.StringVar(&presetStr, "preset", string(mediatexsandstone.DefaultTexRoofPreset), "material color `preset` ("+strings.Join(mediatexsandstone.ListTexRoofPresets(), ", ")+")")
	fs.IntVar(&cols, "cols", mediatexsandstone.DefaultTexRoofCols, fmt.Sprintf("tile or panel `columns` across X (%d..%d)", mediatexsandstone.MinTexRoofCols, mediatexsandstone.MaxTexRoofCols))
	fs.IntVar(&rows, "rows", mediatexsandstone.DefaultTexRoofRows, fmt.Sprintf("tile or eaves `rows` across Y (%d..%d)", mediatexsandstone.MinTexRoofRows, mediatexsandstone.MaxTexRoofRows))
	fs.Float64Var(&moss, "moss", mediatexsandstone.DefaultTexRoofMoss, fmt.Sprintf("mossy lichen seam `coverage` (%g..%g)", mediatexsandstone.MinTexRoofMoss, mediatexsandstone.MaxTexRoofMoss))
	fs.Float64Var(&wear, "wear", mediatexsandstone.DefaultTexRoofWear, fmt.Sprintf("per-tile tonal aging, soot, and edge chipping `wear` (%g..%g)", mediatexsandstone.MinTexRoofWear, mediatexsandstone.MaxTexRoofWear))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexRoofSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output roof texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex roof takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex roof requires -o <output.png>")
		}

		mode, err := mediatexsandstone.ParseTexRoofMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexsandstone.ParseTexRoofPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if err := trofCheckIntRange("width", width, mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim); err != nil {
			return err
		}
		if err := trofCheckIntRange("height", height, mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim); err != nil {
			return err
		}
		if err := trofCheckIntRange("cols", cols, mediatexsandstone.MinTexRoofCols, mediatexsandstone.MaxTexRoofCols); err != nil {
			return err
		}
		if err := trofCheckIntRange("rows", rows, mediatexsandstone.MinTexRoofRows, mediatexsandstone.MaxTexRoofRows); err != nil {
			return err
		}
		if err := trofCheckFloatRange("moss", moss, mediatexsandstone.MinTexRoofMoss, mediatexsandstone.MaxTexRoofMoss); err != nil {
			return err
		}
		if err := trofCheckFloatRange("wear", wear, mediatexsandstone.MinTexRoofWear, mediatexsandstone.MaxTexRoofWear); err != nil {
			return err
		}

		opts := mediatexsandstone.TexRoofOptions{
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

		report, err := mediatexsandstone.GenerateTexRoofFile(out, opts)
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
