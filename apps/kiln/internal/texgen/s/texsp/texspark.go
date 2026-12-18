package texsp

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexsparkCommand = &clikit.Command{
	Name:    "texspark",
	Summary: "Generate procedural game VFX particle, flare, shockwave, slash-arc, and magic-rune sprite textures",
	Define:  tspkDefine,
}

type tspkResult struct {
	clikit.Result
	media.TexSparkReport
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

	fs.StringVar(&shapeStr, "shape", string(media.DefaultTexSparkShape), "VFX sprite `shape` ("+strings.Join(media.ListTexSparkShapes(), ", ")+")")
	fs.IntVar(&width, "width", media.DefaultTexSparkWidth, fmt.Sprintf("output width in `pixels` (%d..%d)", media.MinTexSparkDim, media.MaxTexSparkDim))
	fs.IntVar(&height, "height", media.DefaultTexSparkHeight, fmt.Sprintf("output height in `pixels` (%d..%d)", media.MinTexSparkDim, media.MaxTexSparkDim))
	fs.StringVar(&sizeStr, "size", "", fmt.Sprintf("shorthand output size `N|WxH` in pixels (%d..%d; overridden by -width/-height)", media.MinTexSparkDim, media.MaxTexSparkDim))
	fs.StringVar(&colorHex, "color", media.DefaultTexSparkColor, "outer glow hex `#RRGGBB` color")
	fs.StringVar(&coreHex, "core-color", media.DefaultTexSparkCoreColor, "hot core hex `#RRGGBB` color")
	fs.Float64Var(&softness, "softness", media.DefaultTexSparkSoftness, fmt.Sprintf("falloff `softness` (> 0..%g)", media.MaxTexSparkSoftness))
	fs.Float64Var(&thickness, "thickness", media.DefaultTexSparkThickness, fmt.Sprintf("ring, slash, rune, or streak `thickness` (> 0..%g)", media.MaxTexSparkThickness))
	fs.IntVar(&arms, "arms", media.DefaultTexSparkArms, fmt.Sprintf("spike or polygon `arms` for star and rune-ring (%d..%d)", media.MinTexSparkArms, media.MaxTexSparkArms))
	fs.Float64Var(&angle, "angle", media.DefaultTexSparkAngle, "sprite rotation `degrees`")
	fs.Float64Var(&noiseAmt, "noise", media.DefaultTexSparkNoise, fmt.Sprintf("fBM turbulence `amount` (%g..%g)", media.MinTexSparkNoise, media.MaxTexSparkNoise))
	fs.BoolVar(&premultiply, "premultiply", false, "output premultiplied alpha RGB for additive/premul shaders")
	fs.BoolVar(&opaqueBg, "opaque-bg", false, "render over opaque black background (alpha=255) for pure additive blending")
	fs.Int64Var(&seed, "seed", media.DefaultTexSparkSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output VFX sprite PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texspark takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texspark requires -o <output.png>")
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

		shape, err := media.ParseTexSparkShape(shapeStr)
		if err != nil {
			return clikit.Usagef("-shape: %v", err)
		}
		if err := tspkCheckIntRange("width", width, media.MinTexSparkDim, media.MaxTexSparkDim); err != nil {
			return err
		}
		if err := tspkCheckIntRange("height", height, media.MinTexSparkDim, media.MaxTexSparkDim); err != nil {
			return err
		}
		if err := tspkCheckHex("color", colorHex); err != nil {
			return err
		}
		if err := tspkCheckHex("core-color", coreHex); err != nil {
			return err
		}
		if math.IsNaN(softness) || math.IsInf(softness, 0) || softness <= 0 || softness > media.MaxTexSparkSoftness {
			return clikit.Usagef("-softness must be > 0 and <= %g, got %v", media.MaxTexSparkSoftness, softness)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 || thickness > media.MaxTexSparkThickness {
			return clikit.Usagef("-thickness must be > 0 and <= %g, got %v", media.MaxTexSparkThickness, thickness)
		}
		if err := tspkCheckIntRange("arms", arms, media.MinTexSparkArms, media.MaxTexSparkArms); err != nil {
			return err
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}
		if err := tspkCheckFloatRange("noise", noiseAmt, media.MinTexSparkNoise, media.MaxTexSparkNoise); err != nil {
			return err
		}

		opts := media.TexSparkOptions{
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

		report, err := media.GenerateTexSparkFile(out, opts)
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
