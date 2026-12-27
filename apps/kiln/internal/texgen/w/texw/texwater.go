package texw

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexwaterCommand = &clikit.Command{
	Name:    "texwater",
	Summary: "Synthesize seamless tileable water surface textures, wave heightmaps, tangent-space normal maps, and loop-animatable Gerstner-wave and ripple normal maps; for animated FFT ocean map sequences use kiln ocean",
	Define:  twtrDefine,
	OutExts: []string{".png", ".jpg", ".jpeg"},
}

type twtrResult struct {
	clikit.Result
	*mediatexwear.TexWaterReport
	// Gerstner is the report of a -wave-normal map, which takes the place of the surface's.
	Gerstner *mediatexwear.TexWaterNormalReport `json:"gerstner,omitempty"`
}

// twtrPresets are the Gerstner-wave and ripple normal map presets -wave-normal selects, drawn by mediatexwear.TexWaterNormal instead of the -mode surface.
var twtrPresets = []string{"ocean", "pond", "rain", "river"}

func twtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		phase        float64
		choppiness   float64
		foam         float64
		normalMap    bool
		heightMap    bool
		deepColor    string
		shallowColor string
		seed         int64
		out          string
		asJSON       bool
		preset       string
		waves        int
		strength     float64
		windAngle    float64
		flipY        bool
	)
	gerstner := mediatexwear.DefaultTexWaterNormalOptions()

	fs.IntVar(&width, "width", mediatexwear.DefaultTexWaterWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexwear.MinTexWaterDim, mediatexwear.MaxTexWaterDim))
	fs.IntVar(&height, "height", mediatexwear.DefaultTexWaterHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexwear.MinTexWaterDim, mediatexwear.MaxTexWaterDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexwear.MinTexWaterDim, mediatexwear.MaxTexWaterDim)
	fs.StringVar(&modeStr, "mode", string(mediatexwear.DefaultTexWaterMode), "water surface synthesis `mode` ("+strings.Join(mediatexwear.ListTexWaterModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexwear.DefaultTexWaterScale, fmt.Sprintf("periodic integer wave `frequency` for seamless tiling (%d..%d)", mediatexwear.MinTexWaterScale, mediatexwear.MaxTexWaterScale))
	fs.Float64Var(&phase, "phase", mediatexwear.DefaultTexWaterPhase, "periodic animation `phase` in [0, 1) where 0 and 1 match identically")
	fs.Float64Var(&choppiness, "choppiness", mediatexwear.DefaultTexWaterChoppiness, fmt.Sprintf("wave crest steepness and ridge `sharpness` (%g..%g)", mediatexwear.MinTexWaterChoppiness, mediatexwear.MaxTexWaterChoppiness))
	fs.Float64Var(&foam, "foam", mediatexwear.DefaultTexWaterFoam, fmt.Sprintf("whitecap and stylized foam `coverage` (%g..%g)", mediatexwear.MinTexWaterFoam, mediatexwear.MaxTexWaterFoam))
	fs.BoolVar(&normalMap, "normal-map", false, "output tangent-space RGB normal map derived from the periodic wave heightfield")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale wave heightfield instead of shaded albedo")
	fs.StringVar(&deepColor, "deep-color", "", "optional deep water `#RRGGBB` hex override")
	fs.StringVar(&shallowColor, "shallow-color", "", "optional shallow water `#RRGGBB` hex override")
	fs.Int64Var(&seed, "seed", mediatexwear.DefaultTexWaterSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output water texture PNG `file` (required; a -wave-normal map may also be JPEG)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&preset, "wave-normal", "", "write a square, loop-animatable Gerstner-wave and ripple tangent-space normal map of this `water` ("+strings.Join(twtrPresets, ", ")+") instead of the -mode surface, 32..2048 pixels a side, taking -phase, -seed, -waves, -strength, -wind-angle and -directx")
	fs.IntVar(&waves, "waves", gerstner.Waves, "with -wave-normal, the number of harmonic wave components or rain `drops` (2..48)")
	fs.Float64Var(&strength, "strength", gerstner.Strength, "with -wave-normal, the normal slope `intensity` (> 0)")
	fs.Float64Var(&windAngle, "wind-angle", gerstner.WindAngle, "with -wave-normal, the dominant wave travel `angle` in degrees")
	fs.BoolVar(&flipY, "directx", gerstner.FlipY, "with -wave-normal, write the normal map in the DirectX convention (-Y, green down)")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex water takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex water requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if strings.TrimSpace(preset) != "" {
			return twtrGerstner(a, set, out, preset, width, height, waves, strength, windAngle, phase, flipY, seed, asJSON)
		}
		for _, name := range []string{"waves", "strength", "wind-angle", "directx"} {
			if set[name] {
				return clikit.Usagef("-%s applies to a -wave-normal map", name)
			}
		}
		if normalMap && heightMap {
			return clikit.Usagef("gen tex water cannot use -normal-map and -heightmap together")
		}

		mode, err := mediatexwear.ParseTexWaterMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := twtrCheckIntRange("width", width, mediatexwear.MinTexWaterDim, mediatexwear.MaxTexWaterDim); err != nil {
			return err
		}
		if err := twtrCheckIntRange("height", height, mediatexwear.MinTexWaterDim, mediatexwear.MaxTexWaterDim); err != nil {
			return err
		}
		if err := twtrCheckIntRange("scale", scale, mediatexwear.MinTexWaterScale, mediatexwear.MaxTexWaterScale); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}
		if err := twtrCheckFloatRange("choppiness", choppiness, mediatexwear.MinTexWaterChoppiness, mediatexwear.MaxTexWaterChoppiness); err != nil {
			return err
		}
		if err := twtrCheckFloatRange("foam", foam, mediatexwear.MinTexWaterFoam, mediatexwear.MaxTexWaterFoam); err != nil {
			return err
		}

		opts := mediatexwear.TexWaterOptions{
			Width:         width,
			Height:        height,
			Mode:          mode,
			Scale:         scale,
			Phase:         phase,
			Choppiness:    choppiness,
			ChoppinessSet: true,
			Foam:          foam,
			FoamSet:       true,
			NormalMap:     normalMap,
			HeightMap:     heightMap,
			DeepColor:     deepColor,
			ShallowColor:  shallowColor,
			Seed:          seed,
		}

		report, err := mediatexwear.GenerateTexWaterFile(out, opts)
		if err != nil {
			return err
		}

		doc := twtrResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texwater"},
			TexWaterReport: &report,
		}
		if !asJSON {
			kind := "albedo"
			if report.NormalMap {
				kind = "normal-map"
			} else if report.HeightMap {
				kind = "heightmap"
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, kind=%s, scale=%d, phase=%.3f, foam=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, kind, report.Scale, report.Phase,
				report.FoamFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// twtrGerstner writes the -wave-normal map, a square of -width (and -height) pixels drawn by mediatexwear.TexWaterNormal; the -mode surface's own flags do not apply to it.
func twtrGerstner(a *clikit.IO, set map[string]bool, out, preset string, width, height, waves int, strength, windAngle, phase float64, flipY bool, seed int64, asJSON bool) error {
	for _, name := range []string{"mode", "scale", "choppiness", "foam", "normal-map", "heightmap", "deep-color", "shallow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to a -wave-normal map", name)
		}
	}
	p := strings.ToLower(strings.TrimSpace(preset))
	if !slices.Contains(twtrPresets, p) {
		return clikit.Usagef("-wave-normal must be %s, got %q", strings.Join(twtrPresets, ", "), preset)
	}
	if width != height {
		return clikit.Usagef("a -wave-normal map is square: -width %d and -height %d differ", width, height)
	}
	if width < 32 || width > 2048 {
		return clikit.Usagef("a -wave-normal map is 32 to 2048 pixels a side, got %d", width)
	}
	if waves < 2 || waves > 48 {
		return clikit.Usagef("-waves must be between 2 and 48, got %d", waves)
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
		return clikit.Usagef("-strength must be finite and > 0, got %v", strength)
	}
	if math.IsNaN(windAngle) || math.IsInf(windAngle, 0) {
		return clikit.Usagef("-wind-angle must be finite, got %v", windAngle)
	}
	if math.IsNaN(phase) || math.IsInf(phase, 0) {
		return clikit.Usagef("-phase must be finite, got %v", phase)
	}
	report, err := mediatexwear.TexWaterNormalFile(out, mediatexwear.TexWaterNormalOptions{
		Size:      width,
		Preset:    p,
		Waves:     waves,
		Strength:  strength,
		WindAngle: windAngle,
		Phase:     phase,
		FlipY:     flipY,
		Seed:      seed,
	})
	if err != nil {
		return err
	}
	doc := twtrResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texwater"}, Gerstner: &report}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, waves=%d, strength=%.2f, phase=%.3f, flipY=%t, avgZ=%.3f, maxSlope=%.3f, seamErr=%.4f)\n",
			report.Output, report.Size, report.Size, report.Preset, report.Waves,
			report.Strength, report.Phase, report.FlipY,
			report.AvgZ, report.MaxSlope, report.SeamError)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func twtrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twtrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
