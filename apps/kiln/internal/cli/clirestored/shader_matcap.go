package clirestored

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// tmcpVariant is the generator kiln gen tex matcap ran before it was merged into shader: these values draw what it drew, with the defaults and ranges it had.
var tmcpVariant = clikit.Variant{Command: &clikit.Command{Define: tmcpDefine}, Values: mediatexnormal2height.ListTexMatcapPresets(), Usage: map[string]string{
	"type": "matcap alone, their default",
	"size": "N within 32..2048, default 256",
}}

type tmcpResult struct {
	clikit.Result
	mediatexnormal2height.TexMatcapReport
}

func tmcpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		typeStr      string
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
	// A MatCap is a sphere seen head-on: its disc fills the frame, so the image must be square.
	size := clikit.SquareSizeVar(fs, mediatexnormal2height.DefaultTexMatcapSize, mediatexnormal2height.MinTexMatcapSize, mediatexnormal2height.MaxTexMatcapSize)
	fs.StringVar(&presetStr, "finish", mediatexnormal2height.DefaultTexMatcapPreset, "MatCap `finish` ("+strings.Join(mediatexnormal2height.ListTexMatcapPresets(), ", ")+")")
	fs.StringVar(&typeStr, "type", string(mediatrimsheet.ShaderMatCap), "shader LUT `mode`: matcap")
	fs.StringVar(&baseColor, "base-color", "", "optional `#RRGGBB` base color override")
	fs.StringVar(&rimColor, "rim-color", "", "optional `#RRGGBB` Fresnel rim color override")
	fs.Float64Var(&rimStrength, "rim-strength", -1, fmt.Sprintf("Fresnel rim light `strength` (%g..%g, -1 uses finish default)", mediatexnormal2height.MinTexMatcapRimStrength, mediatexnormal2height.MaxTexMatcapRimStrength))
	fs.Float64Var(&roughness, "roughness", -1, fmt.Sprintf("specular surface `roughness` (%g..%g, -1 uses finish default)", mediatexnormal2height.MinTexMatcapRoughness, mediatexnormal2height.MaxTexMatcapRoughness))
	fs.Float64Var(&metallic, "metallic", -1, fmt.Sprintf("metallic reflection `factor` (%g..%g, -1 uses finish default)", mediatexnormal2height.MinTexMatcapMetallic, mediatexnormal2height.MaxTexMatcapMetallic))
	fs.Float64Var(&keyAzimuth, "key-azimuth", mediatexnormal2height.DefaultTexMatcapKeyAzimuth, "key light horizontal `degrees`")
	fs.Float64Var(&keyElevation, "key-elevation", mediatexnormal2height.DefaultTexMatcapKeyElevation, "key light vertical `degrees`")
	fs.IntVar(&toonSteps, "toon-steps", 0, fmt.Sprintf("cel-shading quantization `bands` (0 = finish default/smooth, %d..%d = quantized)", mediatexnormal2height.MinTexMatcapToonSteps, mediatexnormal2height.MaxTexMatcapToonSteps))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex shader takes no positional arguments, got %d", len(args))
		}
		if mode, err := mediatrimsheet.ParseShaderType(typeStr); err != nil || mode != mediatrimsheet.ShaderMatCap {
			return clikit.Usagef("-finish %s needs -type matcap, got -type %s", presetStr, typeStr)
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex shader requires -o <output.png>")
		}
		if err := size.Check(); err != nil {
			return err
		}
		preset, err := mediatexnormal2height.ParseTexMatcapPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-finish: %v", err)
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
			Size:         size.W,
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
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "shader"},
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
