package texw

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwarningCommand = &clikit.Command{
	Name:    "texwarning",
	Summary: "Synthesize seamless procedural industrial hazard stripes, chevrons, caution borders, radiation decals, and sci-fi airlock PBR maps, and single-map hazard, chevron, racing, crosswalk and barber-pole stripe textures",
	Define:  twrnDefine,
}

type twrnResult struct {
	clikit.Result
	mediatexwear.TexWarningReport
}

func twrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outRoughness string
		outMetallic  string
		outMask      string
		width        int
		height       int
		styleStr     string
		modeStr      string
		stripes      int
		wear         float64
		color1       string
		color2       string
		seed         int64
		asJSON       bool

		tint        string
		duty        float64
		transparent bool
	)

	fs.StringVar(&out, "o", "", "output primary hazard warning PNG `file` (required)")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional extra grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional extra grayscale metallic mask PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional extra grayscale stripe pattern mask PNG `file`")
	fs.IntVar(&width, "width", mediatexwear.DefaultTexWarningWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexWarningHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim)
	fs.StringVar(&styleStr, "style", string(mediatexwear.DefaultTexWarningStyle), "hazard layout `style` ("+strings.Join(mediatexwear.ListTexWarningStyles(), ", ")+"), or the single-map stripes "+strings.Join(tstrStyleNames, ", "))
	fs.StringVar(&modeStr, "mode", string(mediatexwear.DefaultTexWarningMode), "primary output `mode` ("+strings.Join(mediatexwear.ListTexWarningModes(), ", ")+")")
	fs.IntVar(&stripes, "stripes", mediatexwear.DefaultTexWarningStripes, fmt.Sprintf("stripe repeat `count` per tile (%d..%d; %d..%d with the single-map stripes)", mediatexwear.MinTexWarningStripes, mediatexwear.MaxTexWarningStripes, mediatexthatch.MinTexStripesRepeat, mediatexthatch.MaxTexStripesRepeat))
	fs.Float64Var(&wear, "wear", mediatexwear.DefaultTexWarningWear, fmt.Sprintf("chipped paint and scuffing `intensity` (%g..%g; default %g with the single-map stripes)", mediatexwear.MinTexWarningWear, mediatexwear.MaxTexWarningWear, mediatexthatch.DefaultTexStripesWear))
	fs.StringVar(&color1, "color1", mediatexwear.DefaultTexWarningColor1, "primary safety hazard `#RRGGBB` hex color (#RRGGBB or #RRGGBBAA, defaulting to the -tint palette, with the single-map stripes)")
	fs.StringVar(&color2, "color2", mediatexwear.DefaultTexWarningColor2, "secondary contrast `#RRGGBB` hex color (#RRGGBB or #RRGGBBAA, defaulting to the -tint palette and ignored with -transparent, with the single-map stripes)")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexWarningSeed, "deterministic integer `seed` for paint chipping and scuff variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&tint, "tint", string(mediatexthatch.DefaultTexStripesPreset), "with the single-map stripes, color palette `preset` ("+strings.Join(mediatexthatch.ListTexStripesPresets(), ", ")+")")
	fs.Float64Var(&duty, "duty", mediatexthatch.DefaultTexStripesDuty, fmt.Sprintf("with the single-map stripes, primary stripe width `fraction` (%g..%g)", mediatexthatch.MinTexStripesDuty, mediatexthatch.MaxTexStripesDuty))
	fs.BoolVar(&transparent, "transparent", false, "with the single-map stripes, make the background transparent alpha for trim-sheet and road-decal overlays")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex warning takes no positional arguments, got %d", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		key := strings.ToLower(strings.TrimSpace(styleStr))
		if pattern, ok := tstrStyleValues[key]; ok {
			return tstrRun(a, set, pattern, twrnArgs{
				style: key, out: out, size: fs.Lookup("size").Value.String(), width: width, height: height,
				tint: tint, stripes: stripes, duty: duty, wear: wear, color1: color1, color2: color2,
				transparent: transparent, seed: seed, asJSON: asJSON,
			})
		}
		if err := twrnReject(set, key, twrnFlags); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex warning requires -o <output.png>")
		}

		style, err := mediatexwear.ParseTexWarningStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v, or one of the single-map stripes %s", err, strings.Join(tstrStyleNames, ", "))
		}
		mode, err := mediatexwear.ParseTexWarningMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twrnCheckIntRange("width", width, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("height", height, mediatexwear.MinTexWarningDim, mediatexwear.MaxTexWarningDim); err != nil {
			return err
		}
		if err := twrnCheckIntRange("stripes", stripes, mediatexwear.MinTexWarningStripes, mediatexwear.MaxTexWarningStripes); err != nil {
			return err
		}
		if err := twrnCheckFloatRange("wear", wear, mediatexwear.MinTexWarningWear, mediatexwear.MaxTexWarningWear); err != nil {
			return err
		}

		opts := mediatexwear.TexWarningOptions{
			Width:        width,
			Height:       height,
			Style:        style,
			Mode:         mode,
			Stripes:      stripes,
			Wear:         wear,
			Color1:       color1,
			Color2:       color2,
			Seed:         seed,
			OutRoughness: outRoughness,
			OutMetallic:  outMetallic,
			OutMask:      outMask,
		}

		report, err := mediatexwear.GenerateTexWarningFile(out, opts)
		if err != nil {
			return err
		}

		doc := twrnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwarning"},
			TexWarningReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, stripes=%d, wear=%.2f, mask=%.3f, luma=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Stripes, report.Wear, report.MaskCoverage, report.MeanLuminance)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// twrnArgs are the warning flags the merged stripe styles read.
type twrnArgs struct {
	style, out, size, tint, color1, color2 string
	width, height, stripes                 int
	duty, wear                             float64
	transparent, asJSON                    bool
	seed                                   int64
}

// twrnFlags are the warning flags warning's own styles read, besides -style, -o, -seed and -json.
var twrnFlags = []string{"width", "height", "size", "mode", "stripes", "wear", "color1", "color2", "out-roughness", "out-metallic", "out-mask"}

// twrnReject fails on a set flag that -style does not read; every style reads -style, -o, -seed and -json.
func twrnReject(set map[string]bool, style string, reads []string) error {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "style" || name == "o" || name == "seed" || name == "json" || slices.Contains(reads, name) {
			continue
		}
		return clikit.Usagef("-%s does not apply to -style %s", name, style)
	}
	return nil
}

// twrnSize returns the output size of a merged style from -size N|WxH, or from -width and -height, with that style's own defaults and range.
func twrnSize(set map[string]bool, v twrnArgs, defW, defH, lo, hi int) (int, int, error) {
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
	w, h := defW, defH
	if set["width"] {
		w = v.width
	}
	if set["height"] {
		h = v.height
	}
	if err := twrnCheckIntRange("width", w, lo, hi); err != nil {
		return 0, 0, err
	}
	if err := twrnCheckIntRange("height", h, lo, hi); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func twrnCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twrnCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
