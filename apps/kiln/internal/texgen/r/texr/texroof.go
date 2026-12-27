package texr

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexroofCommand = &clikit.Command{
	Name:    "texroof",
	Summary: "Synthesize seamless procedural terracotta, slate, thatch, standing-seam metal, colorable clay barrel, stone slate, scallop, wood shake and straw thatch roofing, five-map Welsh, scalloped and mossy slate shingle and Spanish, Tuscan and glazed imperial clay barrel tile, Victorian fish-scale shingle, and overlapping scale shingle PBR textures",
	Define:  trofDefine,
	Out:     clikit.OutByStyle,
}

type trofResult struct {
	clikit.Result
	mediatexsandstone.TexRoofReport
}

// trofVariants are the generators merged into gen tex roof.
var trofVariants = []clikit.Variant{ttrcrVariant}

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

		channel      string
		color1       string
		color2       string
		mossColor    string
		outHeight    string
		outRoughness string
		outMask      string
		repeat       int
		tint         string

		outAlbedo     string
		outNormal     string
		outAO         string
		overlap       float64
		grainStrength float64
		variation     float64
	)

	fs.IntVar(&width, "width", mediatexsandstone.DefaultTexRoofWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim))
	fs.IntVar(&height, "height", mediatexsandstone.DefaultTexRoofHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexsandstone.MinTexRoofDim, mediatexsandstone.MaxTexRoofDim)
	fs.StringVar(&modeStr, "mode", string(mediatexsandstone.DefaultTexRoofMode), "roofing geometry `mode` ("+strings.Join(mediatexsandstone.ListTexRoofModes(), ", ")+"), the colorable roofing "+strings.Join(trfgModeNames, ", ")+", the slate shingles "+strings.Join(tsltrModeNames, ", ")+", which write albedo, normal, roughness, ao and height maps, or the shingles "+strings.Join(slices.Concat(tshgModeNames, tsclModeNames), ", "))
	fs.StringVar(&presetStr, "finish", string(mediatexsandstone.DefaultTexRoofPreset), "material color `finish` ("+strings.Join(mediatexsandstone.ListTexRoofPresets(), ", ")+"), or with -mode "+strings.Join(tsclModeNames, ", ")+" ("+strings.Join(mediasprite.ListTexScalesPresets(), ", ")+"; default "+string(mediasprite.DefaultTexScalesPreset)+")")
	fs.IntVar(&cols, "cols", mediatexsandstone.DefaultTexRoofCols, fmt.Sprintf("tile or panel `columns` across X (%d..%d; %d..%d with the colorable roofing; default %d with -mode %s)", mediatexsandstone.MinTexRoofCols, mediatexsandstone.MaxTexRoofCols, mediatexsandstone.MinTexRoofingCols, mediatexsandstone.MaxTexRoofingCols, mediatexspecaa.DefaultTexShingleCols, strings.Join(tshgModeNames, ", ")))
	fs.IntVar(&rows, "rows", mediatexsandstone.DefaultTexRoofRows, fmt.Sprintf("tile or eaves `rows` across Y (%d..%d; %d..%d with the colorable roofing; default %d with -mode %s)", mediatexsandstone.MinTexRoofRows, mediatexsandstone.MaxTexRoofRows, mediatexsandstone.MinTexRoofingRows, mediatexsandstone.MaxTexRoofingRows, mediasprite.DefaultTexScalesRows, strings.Join(tsclModeNames, ", ")))
	fs.Float64Var(&moss, "moss", mediatexsandstone.DefaultTexRoofMoss, fmt.Sprintf("mossy lichen seam `coverage` (%g..%g; default %g with the colorable roofing and %g with -mode %s)", mediatexsandstone.MinTexRoofMoss, mediatexsandstone.MaxTexRoofMoss, mediatexsandstone.DefaultTexRoofingMoss, mediatexspecaa.DefaultTexShingleMossAmount, strings.Join(tshgModeNames, ", ")))
	fs.Float64Var(&wear, "wear", mediatexsandstone.DefaultTexRoofWear, fmt.Sprintf("per-tile tonal aging, soot, and edge chipping `wear` (%g..%g; default %g with the slate shingles and %g with -mode %s)", mediatexsandstone.MinTexRoofWear, mediatexsandstone.MaxTexRoofWear, tsltrDefaultWear, mediatexspecaa.DefaultTexShingleWeathering, strings.Join(tshgModeNames, ", ")))
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/bump map instead of RGB albedo")
	fs.Int64Var(&seed, "seed", mediatexsandstone.DefaultTexRoofSeed, fmt.Sprintf("deterministic integer `seed` (default %d with the slate shingles)", tsltrDefaultSeed))
	fs.StringVar(&out, "o", "", "output roof texture PNG `file`; with the slate shingles and "+strings.Join(ttrcrStyles, ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&channel, "channel", string(mediatexsandstone.DefaultTexRoofingMode), "with the colorable roofing, primary output `channel` ("+strings.Join(mediatexsandstone.ListTexRoofingModes(), ", ")+"), or with -mode "+strings.Join(tshgModeNames, ", ")+" ("+strings.Join(mediatexspecaa.ListTexShingleModes(), ", ")+")")
	fs.StringVar(&color1, "color1", "", "with the colorable roofing or -mode "+strings.Join(tsclModeNames, ", ")+", primary tile `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&color2, "color2", "", "with the colorable roofing or -mode "+strings.Join(tsclModeNames, ", ")+", secondary tile `#RRGGBB` hex color (defaults to style palette)")
	fs.StringVar(&mossColor, "moss-color", mediatexsandstone.DefaultTexRoofingMossColor, "with the colorable roofing, moss and lichen `#RRGGBB` hex color")
	fs.StringVar(&outHeight, "out-height", "", "with the colorable roofing or -mode "+strings.Join(tshgModeNames, ", ")+", optional grayscale heightmap PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "with the colorable roofing or -mode "+strings.Join(tshgModeNames, ", ")+", optional grayscale roughness PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "with the colorable roofing, optional tile-vs-seam mask PNG `file`")
	fs.IntVar(&repeat, "repeat", tsltrDefaultRepeat, fmt.Sprintf("with the slate shingles, shingle column `repeat` count per tile (%d..%d)", tsltrMinRepeat, tsltrMaxRepeat))
	fs.StringVar(&tint, "tint", "", "with the slate shingles, optional slate base tint `#RRGGBB` hex color override")
	fs.StringVar(&outAlbedo, "out-albedo", "", "with -mode "+strings.Join(tshgModeNames, ", ")+", optional companion albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "with -mode "+strings.Join(tshgModeNames, ", ")+", optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "with -mode "+strings.Join(tshgModeNames, ", ")+", optional companion grayscale ambient occlusion map PNG `file`")
	fs.Float64Var(&overlap, "overlap", mediatexspecaa.DefaultTexShingleOverlap, fmt.Sprintf("with -mode %s, course overhang `overlap` fraction (%g..%g)", strings.Join(tshgModeNames, ", "), mediatexspecaa.MinTexShingleOverlap, mediatexspecaa.MaxTexShingleOverlap))
	fs.Float64Var(&variation, "variation", mediasprite.DefaultTexScalesVariation, fmt.Sprintf("with -mode %s, per-scale color and value `jitter` (%g..%g)", strings.Join(tsclModeNames, ", "), mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation))
	fs.Float64Var(&grainStrength, "grain-strength", mediatexspecaa.DefaultTexShingleGrainStrength, fmt.Sprintf("with -mode %s, wood grain, mineral grit, or slate cleavage `intensity` (%g..%g)", strings.Join(tshgModeNames, ", "), mediatexspecaa.MinTexShingleGrainStrength, mediatexspecaa.MaxTexShingleGrainStrength))
	runVariant := clikit.TakeVariants(a, fs, "mode", trofVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex roof takes no positional arguments, got %d", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		key := strings.ToLower(strings.TrimSpace(modeStr))
		_, maps := tsltrModeValues[key]
		if err := clikit.CheckTextureOut(out, maps); err != nil {
			return err
		}
		merged := trofArgs{
			mode: key, out: out, size: fs.Lookup("size").Value.String(), width: width, height: height,
			rows: rows, cols: cols, moss: moss, wear: wear, heightMap: heightMap, seed: seed, asJSON: asJSON,
			channel: strings.ToLower(strings.TrimSpace(channel)), color1: color1, color2: color2, mossColor: mossColor,
			outHeight: outHeight, outRoughness: outRoughness, outMask: outMask, repeat: repeat, tint: tint,
			outAlbedo: outAlbedo, outNormal: outNormal, outAO: outAO, overlap: overlap, grainStrength: grainStrength,
			preset: presetStr, variation: variation,
		}
		if style, ok := trfgModeValues[key]; ok {
			return trfgRun(a, set, style, merged)
		}
		if style, ok := tsltrModeValues[key]; ok {
			return tsltrRun(a, set, style, merged)
		}
		if preset, ok := tshgModeValues[key]; ok {
			return tshgRun(a, set, preset, merged)
		}
		if pattern, ok := tsclModeValues[key]; ok {
			return tsclRun(a, set, pattern, merged)
		}
		if err := trofReject(set, key, trofFlags); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex roof requires -o <output.png>")
		}

		mode, err := mediatexsandstone.ParseTexRoofMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v, or one of the colorable roofing %s or the five-map tiles %s", err, strings.Join(trfgModeNames, ", "), strings.Join(clikit.VariantValues(tsltrModeNames, trofVariants...), ", "))
		}
		preset, err := mediatexsandstone.ParseTexRoofPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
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

// trofArgs are the roof flags the merged roofing, slate shingle, shingle and scale shingle modes read.
type trofArgs struct {
	mode, out, size                          string
	width, height, rows, cols, repeat        int
	moss, wear                               float64
	heightMap, asJSON                        bool
	seed                                     int64
	channel, color1, color2, mossColor, tint string
	outHeight, outRoughness, outMask         string
	outAlbedo, outNormal, outAO              string
	overlap, grainStrength                   float64
	preset                                   string
	variation                                float64
}

// trofFlags are the roof flags roof's own modes read.
var trofFlags = []string{"width", "height", "size", "finish", "cols", "rows", "moss", "wear", "heightmap"}

// trofReject fails on a set flag that -mode does not read; every mode reads -mode, -o, -seed and -json.
func trofReject(set map[string]bool, mode string, reads []string) error {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "mode" || name == "o" || name == "seed" || name == "json" || slices.Contains(reads, name) {
			continue
		}
		return clikit.Usagef("-%s does not apply to -mode %s", name, mode)
	}
	return nil
}

// trofSize returns the output size of a merged mode from -size N|WxH, or from -width and -height, with that mode's own defaults and range.
func trofSize(set map[string]bool, v trofArgs, defW, defH, lo, hi int) (int, int, error) {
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
	w := trofPickInt(set, "width", v.width, defW)
	h := trofPickInt(set, "height", v.height, defH)
	if err := trofCheckIntRange("width", w, lo, hi); err != nil {
		return 0, 0, err
	}
	if err := trofCheckIntRange("height", h, lo, hi); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func trofPick(set map[string]bool, name, flagValue, rDefault string) string {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func trofPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func trofPickFloat(set map[string]bool, name string, flagValue, rDefault float64) float64 {
	if set[name] {
		return flagValue
	}
	return rDefault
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
