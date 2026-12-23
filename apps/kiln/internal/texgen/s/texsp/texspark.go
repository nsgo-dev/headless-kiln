package texsp

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsparkCommand = &clikit.Command{
	Name:    "texspark",
	Summary: "Generate procedural game VFX particle, flare, shockwave, slash-arc, and magic-rune sprite textures",
	Define:  tspkDefine,
}

type tspkResult struct {
	clikit.Result
	mediatexspecaa.TexSparkReport
}

func tspkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		shapeStr    string
		width       int
		height      int
		sizeStr     string
		colorHex    string
		coreHex     string
		softness    float64
		thickness   float64
		arms        int
		angle       float64
		noiseAmt    float64
		premultiply bool
		opaqueBg    bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&shapeStr, "shape", string(mediatexspecaa.DefaultTexSparkShape), "VFX sprite `shape` ("+strings.Join(mediatexspecaa.ListTexSparkShapes(), ", ")+")")
	fs.IntVar(&width, "width", mediatexspecaa.DefaultTexSparkWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", mediatexspecaa.MinTexSparkDim, mediatexspecaa.MaxTexSparkDim))
	fs.IntVar(&height, "height", mediatexspecaa.DefaultTexSparkHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", mediatexspecaa.MinTexSparkDim, mediatexspecaa.MaxTexSparkDim))
	fs.StringVar(&sizeStr, "size", "", fmt.Sprintf("shorthand output size `N|WxH` in pixels (%d..%d; overridden by -width/-height)", mediatexspecaa.MinTexSparkDim, mediatexspecaa.MaxTexSparkDim))
	fs.StringVar(&colorHex, "color", mediatexspecaa.DefaultTexSparkColor, "outer glow hex `#RRGGBB` color")
	fs.StringVar(&coreHex, "core-color", mediatexspecaa.DefaultTexSparkCoreColor, "hot core hex `#RRGGBB` color")
	fs.Float64Var(&softness, "softness", mediatexspecaa.DefaultTexSparkSoftness, fmt.Sprintf("falloff `softness` (> 0..%g)", mediatexspecaa.MaxTexSparkSoftness))
	fs.Float64Var(&thickness, "thickness", mediatexspecaa.DefaultTexSparkThickness, fmt.Sprintf("ring, slash, rune, or streak `thickness` (> 0..%g)", mediatexspecaa.MaxTexSparkThickness))
	fs.IntVar(&arms, "arms", mediatexspecaa.DefaultTexSparkArms, fmt.Sprintf("spike or polygon `arms` for star and rune-ring (%d..%d)", mediatexspecaa.MinTexSparkArms, mediatexspecaa.MaxTexSparkArms))
	fs.Float64Var(&angle, "angle", mediatexspecaa.DefaultTexSparkAngle, "sprite rotation `degrees`")
	fs.Float64Var(&noiseAmt, "noise", mediatexspecaa.DefaultTexSparkNoise, fmt.Sprintf("fBM turbulence `amount` (%g..%g)", mediatexspecaa.MinTexSparkNoise, mediatexspecaa.MaxTexSparkNoise))
	fs.BoolVar(&premultiply, "premultiply", false, "output premultiplied alpha RGB for additive/premul shaders")
	fs.BoolVar(&opaqueBg, "opaque-bg", false, "render over opaque black background (alpha=255) for pure additive blending")
	fs.Int64Var(&seed, "seed", mediatexspecaa.DefaultTexSparkSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex spark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex spark requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if strings.TrimSpace(sizeStr) != "" {
			sw, sh, err := tspkParseSize(sizeStr)
			if err != nil {
				return clikit.Usagef("-size: %v", err)
			}
			if !set["width"] {
				width = sw
			}
			if !set["height"] {
				height = sh
			}
		}

		shape, err := mediatexspecaa.ParseTexSparkShape(shapeStr)
		if err != nil {
			return clikit.Usagef("-shape: %v", err)
		}
		if err := tspkCheckIntRange("width", width, mediatexspecaa.MinTexSparkDim, mediatexspecaa.MaxTexSparkDim); err != nil {
			return err
		}
		if err := tspkCheckIntRange("height", height, mediatexspecaa.MinTexSparkDim, mediatexspecaa.MaxTexSparkDim); err != nil {
			return err
		}
		if err := tspkCheckHex("color", colorHex); err != nil {
			return err
		}
		if err := tspkCheckHex("core-color", coreHex); err != nil {
			return err
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness <= 0 || softness > mediatexspecaa.MaxTexSparkSoftness {
			return clikit.Usagef("-softness must be > 0 and <= %g, got %v", mediatexspecaa.MaxTexSparkSoftness, softness)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 || thickness > mediatexspecaa.MaxTexSparkThickness {
			return clikit.Usagef("-thickness must be > 0 and <= %g, got %v", mediatexspecaa.MaxTexSparkThickness, thickness)
		}
		if err := tspkCheckIntRange("arms", arms, mediatexspecaa.MinTexSparkArms, mediatexspecaa.MaxTexSparkArms); err != nil {
			return err
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tspkCheckFloatRange("noise", noiseAmt, mediatexspecaa.MinTexSparkNoise, mediatexspecaa.MaxTexSparkNoise); err != nil {
			return err
		}

		opts := mediatexspecaa.TexSparkOptions{
			Shape:       shape,
			Width:       width,
			Height:      height,
			Color:       colorHex,
			CoreColor:   coreHex,
			Softness:    softness,
			Thickness:   thickness,
			Arms:        arms,
			Angle:       angle,
			Noise:       noiseAmt,
			Premultiply: premultiply,
			OpaqueBg:    opaqueBg,
			Seed:        seed,
		}

		report, err := mediatexspecaa.GenerateTexSparkFile(out, opts)
		if err != nil {
			return err
		}

		doc := tspkResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texspark"},
			TexSparkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %dx%d, cov=%.3f, borderAlpha=%.4f, peakLuma=%.3f, premul=%t, opaqueBg=%t)\n",
				report.Output, report.Shape, report.Width, report.Height,
				report.Coverage, report.MaxBorderAlpha, report.PeakLuma,
				report.Premultiply, report.OpaqueBg)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tspkParseSize(raw string) (int, int, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if ws, hs, ok := strings.Cut(s, "x"); ok {
		w, errW := strconv.Atoi(strings.TrimSpace(ws))
		h, errH := strconv.Atoi(strings.TrimSpace(hs))
		if errW != nil || errH != nil {
			return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
		}
		return w, h, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("want N or WxH with whole numbers, got %q", raw)
	}
	return n, n, nil
}

func tspkCheckHex(name, raw string) error {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 3 && len(s) != 6 && len(s) != 8 {
		return clikit.Usagef("-%s must be a valid hex color (#RRGGBB), got %q", name, raw)
	}
	if _, err := strconv.ParseUint(s, 16, 32); err != nil {
		return clikit.Usagef("-%s must be a valid hex color (#RRGGBB), got %q", name, raw)
	}
	return nil
}

func tspkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tspkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
