package texw

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexwoodCommand = &clikit.Command{
	Name:    "texwood",
	Summary: "Synthesize seamless procedural wood grain, floorboards, herringbone parquet, end-grain, continuous timber, and staggered, decking, parquet, chevron and shipdeck plank PBR textures",
	Define:  twodDefine,
	Out:     clikit.OutByStyle,
}

type twodResult struct {
	clikit.Result
	mediatrimsheet.TexWoodReport
}

func twodDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		planksX    int
		planksY    int
		ringScale  float64
		distortion float64
		seamWidth  float64
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool

		varnish      float64
		knots        float64
		mode         string
		bevel        float64
		grain        float64
		nails        bool
		color1       string
		color2       string
		gapColor     string
		outHeight    string
		outRoughness string
		outMask      string
	)

	fs.IntVar(&width, "width", mediatrimsheet.DefaultTexWoodWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim))
	fs.IntVar(&height, "height", mediatrimsheet.DefaultTexWoodHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim)
	fs.StringVar(&patternStr, "pattern", string(mediatrimsheet.DefaultTexWoodPattern), "wood layout `pattern` ("+strings.Join(mediatrimsheet.ListTexWoodPatterns(), ", ")+"), "+txwgPattern+" for continuous timber with albedo, normal, roughness, height and ao maps, or the plank layouts "+strings.Join(twdpPatternNames, ", ")+"; kiln gen tex parquet has more patterned wood floors, such as Versailles panels")
	fs.StringVar(&presetStr, "finish", string(mediatrimsheet.DefaultTexWoodPreset), "wood species color `finish` ("+strings.Join(mediatrimsheet.ListTexWoodPresets(), ", ")+"), or with -pattern "+txwgPattern+" its species ("+strings.Join(txwgPresetOrder, ", ")+"; default "+txwgDefaultPreset+")")
	fs.IntVar(&planksX, "planks-x", mediatrimsheet.DefaultTexWoodPlanksX, fmt.Sprintf("plank `columns` across X for planks, herringbone and the plank layouts (%d..%d)", mediatrimsheet.MinTexWoodPlanksX, mediatrimsheet.MaxTexWoodPlanksX))
	fs.IntVar(&planksY, "planks-y", mediatrimsheet.DefaultTexWoodPlanksY, fmt.Sprintf("plank `rows` across Y (%d..%d; default %d with the plank layouts)", mediatrimsheet.MinTexWoodPlanksY, mediatrimsheet.MaxTexWoodPlanksY, mediatrimsheet.DefaultTexWoodPlankRows))
	fs.Float64Var(&ringScale, "rings", mediatrimsheet.DefaultTexWoodRingScale, fmt.Sprintf("annual wood ring `density` (%g..%g; %g..%g, the species' default when omitted, with -pattern %s)", mediatrimsheet.MinTexWoodRingScale, mediatrimsheet.MaxTexWoodRingScale, txwgMinRings, txwgMaxRings, txwgPattern))
	fs.Float64Var(&distortion, "distortion", mediatrimsheet.DefaultTexWoodDistortion, fmt.Sprintf("fBm turbulence grain `distortion` (%g..%g)", mediatrimsheet.MinTexWoodDistortion, mediatrimsheet.MaxTexWoodDistortion))
	fs.Float64Var(&seamWidth, "seam", mediatrimsheet.DefaultTexWoodSeamWidth, fmt.Sprintf("plank bevel seam gap `fraction` (%g..%g; %g..%g, default %g, with the plank layouts)", mediatrimsheet.MinTexWoodSeamWidth, mediatrimsheet.MaxTexWoodSeamWidth, mediatrimsheet.MinTexWoodPlankGap, mediatrimsheet.MaxTexWoodPlankGap, mediatrimsheet.DefaultTexWoodPlankGap))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTexWoodSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output wood texture PNG `file`; with -pattern "+txwgPattern+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.Float64Var(&varnish, "varnish", txwgDefaultVarnish, fmt.Sprintf("with -pattern %s, clearcoat gloss `smoothness` (%g..%g; the species' default when omitted)", txwgPattern, txwgMinVarnish, txwgMaxVarnish))
	fs.Float64Var(&knots, "knots", mediatrimsheet.DefaultTexWoodPlankKnots, fmt.Sprintf("with the plank layouts, wood knot density and `intensity` (%g..%g), or with -pattern %s a whole number of knots (%d..%d; the species' default when omitted)", mediatrimsheet.MinTexWoodPlankKnots, mediatrimsheet.MaxTexWoodPlankKnots, txwgPattern, txwgMinKnots, txwgMaxKnots))
	fs.StringVar(&mode, "mode", string(mediatrimsheet.DefaultTexWoodPlankMode), "with the plank layouts, primary output `mode` ("+strings.Join(mediatrimsheet.ListTexWoodPlankModes(), ", ")+")")
	fs.Float64Var(&bevel, "bevel", mediatrimsheet.DefaultTexWoodPlankBevel, fmt.Sprintf("with the plank layouts, plank edge `bevel` width (%g..%g)", mediatrimsheet.MinTexWoodPlankBevel, mediatrimsheet.MaxTexWoodPlankBevel))
	fs.Float64Var(&grain, "grain", mediatrimsheet.DefaultTexWoodPlankGrain, fmt.Sprintf("with the plank layouts, wood ring and fiber `contrast` (%g..%g)", mediatrimsheet.MinTexWoodPlankGrain, mediatrimsheet.MaxTexWoodPlankGrain))
	fs.BoolVar(&nails, "nails", false, "with the plank layouts, add recessed nail-head or wood-plug dots near plank ends")
	fs.StringVar(&color1, "color1", mediatrimsheet.DefaultTexWoodPlankColor1, "with the plank layouts, primary earlywood `#RRGGBB` hex color")
	fs.StringVar(&color2, "color2", mediatrimsheet.DefaultTexWoodPlankColor2, "with the plank layouts, secondary latewood `#RRGGBB` hex color")
	fs.StringVar(&gapColor, "gap-color", mediatrimsheet.DefaultTexWoodPlankGapColor, "with the plank layouts, plank seam or caulk `#RRGGBB` hex color")
	fs.StringVar(&outHeight, "out-height", "", "with the plank layouts, optional extra grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "with the plank layouts, optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "with the plank layouts, optional extra grayscale plank-vs-seam mask PNG `file`")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wood takes no positional arguments, got %d", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		key := strings.ToLower(strings.TrimSpace(patternStr))
		if err := clikit.CheckTextureOut(out, key == txwgPattern); err != nil {
			return err
		}
		merged := twodArgs{
			pattern: key, out: out, size: fs.Lookup("size").Value.String(), preset: presetStr, mode: mode,
			width: width, height: height, planksX: planksX, planksY: planksY,
			rings: ringScale, seam: seamWidth, varnish: varnish, knots: knots, bevel: bevel, grain: grain,
			heightMap: heightMap, nails: nails, color1: color1, color2: color2, gapColor: gapColor,
			outHeight: outHeight, outRoughness: outRoughness, outMask: outMask, seed: seed, asJSON: asJSON,
		}
		if key == txwgPattern {
			return txwgRun(a, set, merged)
		}
		if p, ok := twdpPatternValues[key]; ok {
			return twdpRun(a, set, p, merged)
		}
		if err := twodReject(set, key, twodFlags); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex wood requires -o <output.png>")
		}

		pattern, err := mediatrimsheet.ParseTexWoodPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v, or %s or one of the plank layouts %s", err, txwgPattern, strings.Join(twdpPatternNames, ", "))
		}
		preset, err := mediatrimsheet.ParseTexWoodPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := twodCheckIntRange("width", width, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("height", height, mediatrimsheet.MinTexWoodDim, mediatrimsheet.MaxTexWoodDim); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-x", planksX, mediatrimsheet.MinTexWoodPlanksX, mediatrimsheet.MaxTexWoodPlanksX); err != nil {
			return err
		}
		if err := twodCheckIntRange("planks-y", planksY, mediatrimsheet.MinTexWoodPlanksY, mediatrimsheet.MaxTexWoodPlanksY); err != nil {
			return err
		}
		if err := twodCheckFloatRange("rings", ringScale, mediatrimsheet.MinTexWoodRingScale, mediatrimsheet.MaxTexWoodRingScale); err != nil {
			return err
		}
		if err := twodCheckFloatRange("distortion", distortion, mediatrimsheet.MinTexWoodDistortion, mediatrimsheet.MaxTexWoodDistortion); err != nil {
			return err
		}
		if err := twodCheckFloatRange("seam", seamWidth, mediatrimsheet.MinTexWoodSeamWidth, mediatrimsheet.MaxTexWoodSeamWidth); err != nil {
			return err
		}

		opts := mediatrimsheet.TexWoodOptions{
			Width:      width,
			Height:     height,
			Pattern:    pattern,
			Preset:     preset,
			PlanksX:    planksX,
			PlanksY:    planksY,
			RingScale:  ringScale,
			Distortion: distortion,
			SeamWidth:  seamWidth,
			HeightMap:  heightMap,
			Seed:       seed,
		}

		report, err := mediatrimsheet.GenerateTexWoodFile(out, opts)
		if err != nil {
			return err
		}

		doc := twodResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwood"},
			TexWoodReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset,
				report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// twodArgs are the wood flags the merged timber and plank patterns read.
type twodArgs struct {
	pattern, out, size, preset, mode          string
	width, height, planksX, planksY           int
	rings, seam, varnish, knots, bevel, grain float64
	heightMap, nails, asJSON                  bool
	color1, color2, gapColor                  string
	outHeight, outRoughness, outMask          string
	seed                                      int64
}

// twodFlags are the wood flags wood's own patterns read, besides -pattern, -o, -seed and -json.
var twodFlags = []string{"width", "height", "size", "finish", "planks-x", "planks-y", "rings", "distortion", "seam", "heightmap"}

// twodReject fails on a set flag that -pattern does not read; every pattern reads -pattern, -o, -seed and -json.
func twodReject(set map[string]bool, pattern string, reads []string) error {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "pattern" || name == "o" || name == "seed" || name == "json" || slices.Contains(reads, name) {
			continue
		}
		return clikit.Usagef("-%s does not apply to -pattern %s", name, pattern)
	}
	return nil
}

// twodSize returns the output size of a merged pattern from -size N|WxH, or from -width and -height, with that pattern's own defaults and range.
func twodSize(set map[string]bool, v twodArgs, defW, defH, lo, hi int) (int, int, error) {
	if set["size"] {
		if set["width"] || set["height"] {
			return 0, 0, clikit.Usagef("-size sets both sides; give -size or -width and -height, not both")
		}
		w, h, err := clikit.ParseSize(v.size)
		if err != nil {
			return 0, 0, clikit.Usagef("-size: %v", err)
		}
		if w < lo || w > hi || h < lo || h > hi {
			return 0, 0, clikit.Usagef("-size sides must be between %d and %d, got %s", lo, hi, v.size)
		}
		return w, h, nil
	}
	w := twodPickInt(set, "width", v.width, defW)
	h := twodPickInt(set, "height", v.height, defH)
	if err := twodCheckIntRange("width", w, lo, hi); err != nil {
		return 0, 0, err
	}
	if err := twodCheckIntRange("height", h, lo, hi); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func twodPick(set map[string]bool, name, flagValue, rDefault string) string {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func twodPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func twodPickFloat(set map[string]bool, name string, flagValue, rDefault float64) float64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func twodCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twodCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
