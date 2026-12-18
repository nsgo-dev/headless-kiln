package texba

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexbarkCommand = &clikit.Command{
	Name:    "texbark",
	Summary: "Synthesize seamless procedural tree bark furrows, birch lenticels, pine plates, and mossy trunk PBR textures",
	Define:  tbarkDefine,
}

type tbarkResult struct {
	clikit.Result
	media.TexBarkReport
}

func tbarkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		speciesStr string
		scale      int
		depth      float64
		moss       float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", media.DefaultTexBarkWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexBarkDim, media.MaxTexBarkDim))
	fs.IntVar(&height, "height", media.DefaultTexBarkHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexBarkDim, media.MaxTexBarkDim))
	fs.StringVar(&speciesStr, "species", string(media.DefaultTexBarkSpecies), "tree bark `species` ("+strings.Join(media.ListTexBarkSpecies(), ", ")+")")
	fs.IntVar(&scale, "scale", media.DefaultTexBarkScale, fmt.Sprintf("integer periodic base `frequency` for seamless tiling (%d..%d)", media.MinTexBarkScale, media.MaxTexBarkScale))
	fs.Float64Var(&depth, "depth", media.DefaultTexBarkDepth, fmt.Sprintf("furrow and fissure `depth` contrast (%g..%g)", media.MinTexBarkDepth, media.MaxTexBarkDepth))
	fs.Float64Var(&moss, "moss", media.DefaultTexBarkMoss, fmt.Sprintf("organic forest `moss` and lichen coverage in crevices (%g..%g)", media.MinTexBarkMoss, media.MaxTexBarkMoss))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", media.DefaultTexBarkSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output tree bark texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texbark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texbark requires -o <output.png>")
		}

		species, err := media.ParseTexBarkSpecies(speciesStr)
		if err != nil {
			return clikit.Usagef("-species: %v", err)
		}
		if err := tbarkCheckIntRange("width", width, media.MinTexBarkDim, media.MaxTexBarkDim); err != nil {
			return err
		}
		if err := tbarkCheckIntRange("height", height, media.MinTexBarkDim, media.MaxTexBarkDim); err != nil {
			return err
		}
		if err := tbarkCheckIntRange("scale", scale, media.MinTexBarkScale, media.MaxTexBarkScale); err != nil {
			return err
		}
		if err := tbarkCheckFloatRange("depth", depth, media.MinTexBarkDepth, media.MaxTexBarkDepth); err != nil {
			return err
		}
		if err := tbarkCheckFloatRange("moss", moss, media.MinTexBarkMoss, media.MaxTexBarkMoss); err != nil {
			return err
		}

		opts := media.TexBarkOptions{
			Width:     width,
			Height:    height,
			Species:   species,
			Scale:     scale,
			Depth:     depth,
			Moss:      moss,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := media.GenerateTexBarkFile(out, opts)
		if err != nil {
			return err
		}

		doc := tbarkResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texbark"},
			TexBarkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, species=%s, scale=%d, moss=%.2f, heightmap=%v, luma=%.4f, edgeDiff=%.4f)\n",
				report.Output, report.Width, report.Height, report.Species, report.Scale,
				report.Moss, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbarkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbarkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
