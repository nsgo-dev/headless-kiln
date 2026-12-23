package texma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var TexmatcapCommand = &clikit.Command{
	Name:    "texmatcap",
	Summary: "Synthesize spherical MatCap shader textures with studio lighting, Fresnel rim, and border extension",
	Define:  tmcpDefine,
}

type tmcpResult struct {
	clikit.Result
	mediatexnormal2height.TexMatcapReport
}

func tmcpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		size         int
		presetStr    string
		baseColor    string
		rimColor     string
		rimStrength  float64
		roughness    float64
		metallic     float64
		keyAzimuth   float64
		keyElevation float64
		toonSteps    int
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output MatCap texture PNG `file` (required)")
	fs.IntVar(&size, "size", mediatexnormal2height.DefaultTexMatcapSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", mediatexnormal2height.MinTexMatcapSize, mediatexnormal2height.MaxTexMatcapSize))
	fs.StringVar(&presetStr, "preset", mediatexnormal2height.DefaultTexMatcapPreset, "MatCap shading `preset` ("+strings.Join(mediatexnormal2height.ListTexMatcapPresets(), ", ")+")")
	fs.StringVar(&baseColor, "base-color", "", "optional `#RRGGBB` base color override")
	fs.StringVar(&rimColor, "rim-color", "", "optional `#RRGGBB` Fresnel rim color override")
	fs.Float64Var(&rimStrength, "rim-strength", -1, fmt.Sprintf("Fresnel rim light `strength` (%g..%g, -1 uses preset default)", mediatexnormal2height.MinTexMatcapRimStrength, mediatexnormal2height.MaxTexMatcapRimStrength))
	fs.Float64Var(&roughness, "roughness", -1, fmt.Sprintf("specular surface `roughness` (%g..%g, -1 uses preset default)", mediatexnormal2height.MinTexMatcapRoughness, mediatexnormal2height.MaxTexMatcapRoughness))
	fs.Float64Var(&metallic, "metallic", -1, fmt.Sprintf("metallic reflection `factor` (%g..%g, -1 uses preset default)", mediatexnormal2height.MinTexMatcapMetallic, mediatexnormal2height.MaxTexMatcapMetallic))
	fs.Float64Var(&keyAzimuth, "key-azimuth", mediatexnormal2height.DefaultTexMatcapKeyAzimuth, "key light horizontal `degrees`")
	fs.Float64Var(&keyElevation, "key-elevation", mediatexnormal2height.DefaultTexMatcapKeyElevation, "key light vertical `degrees`")
	fs.IntVar(&toonSteps, "toon-steps", 0, fmt.Sprintf("cel-shading quantization `bands` (0 = preset default/smooth, %d..%d = quantized)", mediatexnormal2height.MinTexMatcapToonSteps, mediatexnormal2height.MaxTexMatcapToonSteps))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex matcap takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex matcap requires -o <output.png>")
		}
		if size < mediatexnormal2height.MinTexMatcapSize || size > mediatexnormal2height.MaxTexMatcapSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", mediatexnormal2height.MinTexMatcapSize, mediatexnormal2height.MaxTexMatcapSize, size)
		}
		preset, err := mediatexnormal2height.ParseTexMatcapPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if rimStrength != -1 {
			if err := tmcpCheckFloatRange("rim-strength", rimStrength, mediatexnormal2height.MinTexMatcapRimStrength, mediatexnormal2height.MaxTexMatcapRimStrength); err != nil {
				return err
			}
		}
		if roughness != -1 {
			if err := tmcpCheckFloatRange("roughness", roughness, mediatexnormal2height.MinTexMatcapRoughness, mediatexnormal2height.MaxTexMatcapRoughness); err != nil {
				return err
			}
		}
		if metallic != -1 {
			if err := tmcpCheckFloatRange("metallic", metallic, mediatexnormal2height.MinTexMatcapMetallic, mediatexnormal2height.MaxTexMatcapMetallic); err != nil {
				return err
			}
		}
		if math.IsNaN(keyAzimuth) || math.IsInf(keyAzimuth, 0) {
			return clikit.Usagef("-key-azimuth must be finite, got %v", keyAzimuth)
		}
		if math.IsNaN(keyElevation) || math.IsInf(keyElevation, 0) {
			return clikit.Usagef("-key-elevation must be finite, got %v", keyElevation)
		}
		if toonSteps != 0 && (toonSteps < mediatexnormal2height.MinTexMatcapToonSteps || toonSteps > mediatexnormal2height.MaxTexMatcapToonSteps) {
			return clikit.Usagef("-toon-steps must be 0 or between %d and %d, got %d", mediatexnormal2height.MinTexMatcapToonSteps, mediatexnormal2height.MaxTexMatcapToonSteps, toonSteps)
		}

		opts := mediatexnormal2height.TexMatcapOptions{
			Size:         size,
			Preset:       preset,
			BaseColor:    strings.TrimSpace(baseColor),
			RimColor:     strings.TrimSpace(rimColor),
			RimStrength:  rimStrength,
			Roughness:    roughness,
			Metallic:     metallic,
			KeyAzimuth:   keyAzimuth,
			KeyElevation: keyElevation,
			ToonSteps:    toonSteps,
		}

		report, err := mediatexnormal2height.TexMatcapFile(out, opts)
		if err != nil {
			return err
		}

		doc := tmcpResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texmatcap"},
			TexMatcapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, roughness=%.2f, metallic=%.2f, rim=%.2f, toon=%d, meanLuma=%.4f, peakLuma=%.4f)\n",
				report.Output, report.Size, report.Size, report.Preset,
				report.Roughness, report.Metallic, report.RimStrength, report.ToonSteps,
				report.MeanLuma, report.PeakLuma)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmcpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
