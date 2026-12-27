package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmarbleCommand = &clikit.Command{
	Name:    "texmarble",
	Summary: "Synthesize seamless procedural marble, granite, travertine and terrazzo stone, or five PBR maps of Carrara, Nero Marquina and Verde marble slabs with joints or as one jointless surface; kiln gen tex marbletile lays marble in tile patterns",
	Define:  tmrbDefine,
	Out:     clikit.OutByStyle,
}

type tmrbResult struct {
	clikit.Result
	mediatexnormal2height.TexMarbleReport
}

// tmrbVariants are the generators merged into gen tex marble.
var tmrbVariants = []clikit.Variant{tmrbsVariant, tmrbvVariant}

func tmrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      int
		height     int
		patternStr string
		presetStr  string
		scale      float64
		turbulence float64
		sharpness  float64
		baseColor  string
		veinColor  string
		heightMap  bool
		seed       int64
		out        string
		asJSON     bool
	)

	fs.IntVar(&width, "width", mediatexnormal2height.DefaultTexMarbleWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexnormal2height.MinTexMarbleDim, mediatexnormal2height.MaxTexMarbleDim))
	fs.IntVar(&height, "height", mediatexnormal2height.DefaultTexMarbleHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexnormal2height.MinTexMarbleDim, mediatexnormal2height.MaxTexMarbleDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexnormal2height.MinTexMarbleDim, mediatexnormal2height.MaxTexMarbleDim)
	fs.StringVar(&patternStr, "pattern", string(mediatexnormal2height.DefaultTexMarblePattern), "stone `pattern` ("+strings.Join(mediatexnormal2height.ListTexMarblePatterns(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexnormal2height.DefaultTexMarblePreset), "stone color `finish` ("+strings.Join(mediatexnormal2height.ListTexMarblePresets(), ", ")+")")
	fs.Float64Var(&scale, "scale", mediatexnormal2height.DefaultTexMarbleScale, fmt.Sprintf("periodic feature `frequency` (%g..%g; rounded to integer period for seamless tiling)", mediatexnormal2height.MinTexMarbleScale, mediatexnormal2height.MaxTexMarbleScale))
	fs.Float64Var(&turbulence, "turbulence", mediatexnormal2height.DefaultTexMarbleTurbulence, fmt.Sprintf("domain-warp distortion `intensity` (%g..%g)", mediatexnormal2height.MinTexMarbleTurbulence, mediatexnormal2height.MaxTexMarbleTurbulence))
	fs.Float64Var(&sharpness, "sharpness", mediatexnormal2height.DefaultTexMarbleVeinSharpness, fmt.Sprintf("vein and pore contrast `exponent` (%g..%g)", mediatexnormal2height.MinTexMarbleVeinSharpness, mediatexnormal2height.MaxTexMarbleVeinSharpness))
	fs.StringVar(&baseColor, "base", "", "optional base stone `#RRGGBB` hex color override")
	fs.StringVar(&veinColor, "vein", "", "optional vein or aggregate `#RRGGBB` hex color override")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map with recessed veins and pores")
	fs.Int64Var(&seed, "seed", mediatexnormal2height.DefaultTexMarbleSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output stone texture PNG `file`; with a pattern other than "+strings.Join(mediatexnormal2height.ListTexMarblePatterns(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "pattern", tmrbVariants...)
	fs.Lookup("pattern").Usage += "; kiln gen tex granite, travertine and terrazzo are the full versions of granite, travertine and terrazzo"

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if err := clikit.CheckTextureOut(out, false); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex marble takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex marble requires -o <output.png>")
		}

		pattern, err := mediatexnormal2height.ParseTexMarblePattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexnormal2height.ListTexMarblePatterns(), tmrbVariants...), ", "), patternStr)
		}
		preset, err := mediatexnormal2height.ParseTexMarblePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tmrbCheckIntRange("width", width, mediatexnormal2height.MinTexMarbleDim, mediatexnormal2height.MaxTexMarbleDim); err != nil {
			return err
		}
		if err := tmrbCheckIntRange("height", height, mediatexnormal2height.MinTexMarbleDim, mediatexnormal2height.MaxTexMarbleDim); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("scale", scale, mediatexnormal2height.MinTexMarbleScale, mediatexnormal2height.MaxTexMarbleScale); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("turbulence", turbulence, mediatexnormal2height.MinTexMarbleTurbulence, mediatexnormal2height.MaxTexMarbleTurbulence); err != nil {
			return err
		}
		if err := tmrbCheckFloatRange("sharpness", sharpness, mediatexnormal2height.MinTexMarbleVeinSharpness, mediatexnormal2height.MaxTexMarbleVeinSharpness); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMarbleOptions{
			Width:         width,
			Height:        height,
			Pattern:       pattern,
			Preset:        preset,
			Scale:         scale,
			Turbulence:    turbulence,
			TurbulenceSet: true,
			VeinSharpness: sharpness,
			BaseColor:     baseColor,
			VeinColor:     veinColor,
			HeightMap:     heightMap,
			Seed:          seed,
		}

		report, err := mediatexnormal2height.GenerateTexMarbleFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmrbResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texmarble"},
			TexMarbleReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmrbCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmrbCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
