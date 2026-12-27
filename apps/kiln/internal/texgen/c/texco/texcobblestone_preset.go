package texco

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// tcblsPresetOnly are the flags that only the classic cobble generator picked by -style reads.
var tcblsPresetOnly = []string{"heightmap"}

// tcblsPresetIgnored are the cobblestone flags the classic cobble generator picked by -style has no use for.
var tcblsPresetIgnored = []string{"jitter", "roundness", "color1", "color2", "mortar-color", "out-height", "out-roughness", "out-mask"}

// tcblsPresetArgs are the cobblestone flags the classic cobble generator picked by -style reads.
type tcblsPresetArgs struct {
	width, height, scale int
	pattern, preset      string
	gap, moss            float64
	heightMap            bool
	seed                 int64
	out                  string
	asJSON               bool
}

type tcblsPresetResult struct {
	clikit.Result
	mediaexr.TexCobbleReport
}

func tcblsDefinePreset(fs *flag.FlagSet, preset *string, heightMap *bool) {
	fs.StringVar(preset, "style", "", "paving `style`: unset for a plain -pattern, a stone colour of the classic cobble generator ("+strings.Join(mediaexr.ListTexCobblePresets(), ", ")+"), which takes -pattern "+strings.Join(mediaexr.ListTexCobblePatterns(), ", ")+" and its own defaults for -scale, -gap and -moss")
	fs.BoolVar(heightMap, "heightmap", false, "with -style, write a grayscale height map with domed stones bright and mortar joints dark")
}

// tcblsRunPreset draws the classic cobble generator, the one kiln gen tex cobble ran before it was merged into cobblestone, with its own defaults for every flag left unset.
func tcblsRunPreset(a *clikit.IO, set map[string]bool, v tcblsPresetArgs) error {
	for _, name := range tcblsPresetIgnored {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style", name)
		}
	}
	if set["mode"] {
		return clikit.Usagef("-mode does not apply to -style; use -heightmap for the height map")
	}
	patternStr := string(mediaexr.DefaultTexCobblePattern)
	if set["pattern"] {
		patternStr = v.pattern
	}
	pattern, err := mediaexr.ParseTexCobblePattern(patternStr)
	if err != nil {
		return clikit.Usagef("-pattern: %v", err)
	}
	preset, err := mediaexr.ParseTexCobblePreset(v.preset)
	if err != nil {
		return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediaexr.ListTexCobblePresets(), tcblsVariants...), ", "), v.preset)
	}
	scale := mediaexr.DefaultTexCobbleScale
	if set["scale"] {
		scale = v.scale
	}
	mortar := mediaexr.DefaultTexCobbleMortar
	if set["gap"] {
		mortar = v.gap
	}
	moss := mediaexr.DefaultTexCobbleMoss
	if set["moss"] {
		moss = v.moss
	}
	if err := tcblsCheckIntRange("width", v.width, mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim); err != nil {
		return err
	}
	if err := tcblsCheckIntRange("height", v.height, mediaexr.MinTexCobbleDim, mediaexr.MaxTexCobbleDim); err != nil {
		return err
	}
	if err := tcblsCheckIntRange("scale", scale, mediaexr.MinTexCobbleScale, mediaexr.MaxTexCobbleScale); err != nil {
		return err
	}
	if err := tcblsCheckFloatRange("gap", mortar, mediaexr.MinTexCobbleMortar, mediaexr.MaxTexCobbleMortar); err != nil {
		return err
	}
	if err := tcblsCheckFloatRange("moss", moss, mediaexr.MinTexCobbleMoss, mediaexr.MaxTexCobbleMoss); err != nil {
		return err
	}

	report, err := mediaexr.GenerateTexCobbleFile(v.out, mediaexr.TexCobbleOptions{
		Width:     v.width,
		Height:    v.height,
		Pattern:   pattern,
		Preset:    preset,
		Scale:     scale,
		Mortar:    mortar,
		Moss:      moss,
		MossSet:   set["moss"],
		HeightMap: v.heightMap,
		Seed:      v.seed,
	})
	if err != nil {
		return err
	}
	doc := tcblsPresetResult{
		Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texcobblestone"},
		TexCobbleReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, mortar=%.4f, heightmap=%v, luma=%.4f, seam=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
			report.MortarFraction, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
