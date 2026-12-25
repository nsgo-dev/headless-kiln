package texsl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexslimeCommand = &clikit.Command{
	Name:    "texslime",
	Summary: "Synthesize seamless tileable toxic acid slime, bubbling swamp ooze, alien bio-membrane, and ectoplasm textures",
	Define:  tslmDefine,
}

type tslmResult struct {
	clikit.Result
	mediatexspecaa.TexSlimeReport
}

func tslmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		presetStr    string
		scale        int
		bubbles      float64
		phase        float64
		emissiveOnly bool
		heightMap    bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSlimeWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexspecaa.MinTexSlimeDim, mediatexspecaa.MaxTexSlimeDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSlimeHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexspecaa.MinTexSlimeDim, mediatexspecaa.MaxTexSlimeDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexspecaa.MinTexSlimeDim, mediatexspecaa.MaxTexSlimeDim)
	fs.StringVar(&modeStr, "mode", string(mediatexspecaa.DefaultTexSlimeMode), "slime synthesis `mode` ("+strings.Join(mediatexspecaa.ListTexSlimeModes(), ", ")+")")
	fs.StringVar(&presetStr, "finish", string(mediatexspecaa.DefaultTexSlimePreset), "color palette `finish` ("+strings.Join(mediatexspecaa.ListTexSlimePresets(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexspecaa.DefaultTexSlimeScale, fmt.Sprintf("integer periodic cell `frequency` for seamless tiling (%d..%d)", mediatexspecaa.MinTexSlimeScale, mediatexspecaa.MaxTexSlimeScale))
	fs.Float64Var(&bubbles, "bubbles", mediatexspecaa.DefaultTexSlimeBubbles, fmt.Sprintf("bubble and blister `density` and dome prominence (%g..%g)", mediatexspecaa.MinTexSlimeBubbles, mediatexspecaa.MaxTexSlimeBubbles))
	fs.Float64Var(&phase, "phase", mediatexspecaa.DefaultTexSlimePhase, "periodic bubbling and pulsing animation `phase` in [0, 1) (0.0 and 1.0 match bit-for-bit)")
	fs.BoolVar(&emissiveOnly, "emissive", false, "output pure glowing neon-core emissive mask on black")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale heightmap (domed bubbles and veins bright, troughs dark)")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSlimeSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output slime texture PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex slime takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex slime requires -o <output.png>")
		}
		if emissiveOnly && heightMap {
			return clikit.Usagef("-emissive and -heightmap are mutually exclusive")
		}

		mode, err := mediatexspecaa.ParseTexSlimeMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		preset, err := mediatexspecaa.ParseTexSlimePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
		}
		if err := tslmCheckIntRange("width", width, mediatexspecaa.MinTexSlimeDim, mediatexspecaa.MaxTexSlimeDim); err != nil {
			return err
		}
		if err := tslmCheckIntRange("height", height, mediatexspecaa.MinTexSlimeDim, mediatexspecaa.MaxTexSlimeDim); err != nil {
			return err
		}
		if err := tslmCheckIntRange("scale", scale, mediatexspecaa.MinTexSlimeScale, mediatexspecaa.MaxTexSlimeScale); err != nil {
			return err
		}
		if err := tslmCheckFloatRange("bubbles", bubbles, mediatexspecaa.MinTexSlimeBubbles, mediatexspecaa.MaxTexSlimeBubbles); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mediatexspecaa.TexSlimeOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Preset:       preset,
			Scale:        scale,
			Bubbles:      bubbles,
			BubblesSet:   true,
			Phase:        phase,
			EmissiveOnly: emissiveOnly,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := mediatexspecaa.GenerateTexSlimeFile(out, opts)
		if err != nil {
			return err
		}

		doc := tslmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texslime"},
			TexSlimeReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, preset=%s, scale=%d, phase=%.3f, lum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Preset, report.Scale,
				report.Phase, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tslmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tslmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
