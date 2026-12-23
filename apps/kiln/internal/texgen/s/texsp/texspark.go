package texsp

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexsparkCommand = &clikit.Command{
	Name:    "texspark",
	Summary: "Generate procedural game VFX particle, flare, shockwave, slash-arc, magic-rune, radial glow, starburst, vortex, and halo sprite textures",
	Define:  tspkDefine,
}

type tspkResult struct {
	clikit.Result
	*mediatexspecaa.TexSparkReport
	// Radial is the report of a radial shape's sprite, which takes the place of the spark's.
	Radial *mediatexsandstone.TexRadialReport `json:"radial,omitempty"`
}

// tspkRadialShapes are the radial shapes, drawn by mediatexsandstone.GenerateTexRadialFile, by their -shape names; its ring is glow-ring, beside the spark's own ring.
var tspkRadialShapes = map[string]mediatexsandstone.TexRadialShape{
	"glow":      mediatexsandstone.TexRadialShapeGlow,
	"glow-ring": mediatexsandstone.TexRadialShapeRing,
	"starburst": mediatexsandstone.TexRadialShapeStarburst,
	"vortex":    mediatexsandstone.TexRadialShapeVortex,
	"halo":      mediatexsandstone.TexRadialShapeHalo,
}

// tspkRadialShapeNames lists the radial shapes in the order -shape's help gives them.
var tspkRadialShapeNames = []string{"glow", "glow-ring", "starburst", "vortex", "halo"}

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
		falloff     float64
		radius      float64
		twist       float64
	)

	fs.StringVar(&shapeStr, "shape", string(mediatexspecaa.DefaultTexSparkShape), "VFX sprite `shape` ("+strings.Join(slices.Concat(mediatexspecaa.ListTexSparkShapes(), tspkRadialShapeNames), ", ")+"); the radial shapes "+strings.Join(tspkRadialShapeNames, ", ")+" are 16..4096 pixels, take -falloff, -radius and -twist, count their rays or arms with -arms (1..32), and default to -color #38BDF8, -core-color #FFFFFF, -thickness 0.12 (0.01..0.5) and -noise 0 when those are unset")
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
	fs.Float64Var(&falloff, "falloff", mediatexsandstone.DefaultTexRadialFalloff, fmt.Sprintf("radial shapes: falloff `exponent` (%g..%g)", mediatexsandstone.MinTexRadialFalloff, mediatexsandstone.MaxTexRadialFalloff))
	fs.Float64Var(&radius, "radius", mediatexsandstone.DefaultTexRadialRadius, fmt.Sprintf("glow-ring and halo: peak `radius` in normalized [0, 1] (%g..%g)", mediatexsandstone.MinTexRadialRadius, mediatexsandstone.MaxTexRadialRadius))
	fs.Float64Var(&twist, "twist", mediatexsandstone.DefaultTexRadialTwist, fmt.Sprintf("vortex: spiral `twist` factor (%g..%g)", mediatexsandstone.MinTexRadialTwist, mediatexsandstone.MaxTexRadialTwist))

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

		if rs, ok := tspkRadialShapes[strings.ToLower(strings.TrimSpace(shapeStr))]; ok {
			return tspkRadial(a, set, out, rs, width, height, colorHex, coreHex, thickness, arms, noiseAmt, opaqueBg, falloff, radius, twist, seed, asJSON)
		}
		for _, name := range []string{"falloff", "radius", "twist"} {
			if set[name] {
				return clikit.Usagef("-%s applies to the radial shapes, %s", name, strings.Join(tspkRadialShapeNames, ", "))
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
			TexSparkReport: &report,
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

// tspkRadial writes a radial shape's sprite through mediatexsandstone.GenerateTexRadialFile: -color is its outer glow, -core-color its core, -arms its rays, and -opaque-bg its additive RGB on opaque black. -softness, -angle and -premultiply do not apply.
func tspkRadial(a *clikit.IO, set map[string]bool, out string, shape mediatexsandstone.TexRadialShape, width, height int, colorHex, coreHex string, thickness float64, arms int, noiseAmt float64, opaqueBg bool, falloff, radius, twist float64, seed int64, asJSON bool) error {
	for _, name := range []string{"softness", "angle", "premultiply"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to the radial shape %s", name, shape)
		}
	}
	if !set["color"] {
		colorHex = mediatexsandstone.DefaultTexRadialOuterColor
	}
	if !set["core-color"] {
		coreHex = mediatexsandstone.DefaultTexRadialInnerColor
	}
	if err := tspkCheckHex("color", colorHex); err != nil {
		return err
	}
	if err := tspkCheckHex("core-color", coreHex); err != nil {
		return err
	}
	if !set["thickness"] {
		thickness = mediatexsandstone.DefaultTexRadialThickness
	}
	if !set["noise"] {
		noiseAmt = mediatexsandstone.DefaultTexRadialNoise
	}
	if !set["arms"] {
		arms = mediatexsandstone.DefaultTexRadialRays
	}
	if err := tspkCheckIntRange("width", width, mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim); err != nil {
		return err
	}
	if err := tspkCheckIntRange("height", height, mediatexsandstone.MinTexRadialDim, mediatexsandstone.MaxTexRadialDim); err != nil {
		return err
	}
	for _, c := range []struct {
		name   string
		v      float64
		lo, hi float64
	}{
		{"falloff", falloff, mediatexsandstone.MinTexRadialFalloff, mediatexsandstone.MaxTexRadialFalloff},
		{"radius", radius, mediatexsandstone.MinTexRadialRadius, mediatexsandstone.MaxTexRadialRadius},
		{"thickness", thickness, mediatexsandstone.MinTexRadialThickness, mediatexsandstone.MaxTexRadialThickness},
		{"twist", twist, mediatexsandstone.MinTexRadialTwist, mediatexsandstone.MaxTexRadialTwist},
		{"noise", noiseAmt, mediatexsandstone.MinTexRadialNoise, mediatexsandstone.MaxTexRadialNoise},
	} {
		if err := tspkCheckFloatRange(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}
	if err := tspkCheckIntRange("arms", arms, mediatexsandstone.MinTexRadialRays, mediatexsandstone.MaxTexRadialRays); err != nil {
		return err
	}
	report, err := mediatexsandstone.GenerateTexRadialFile(out, mediatexsandstone.TexRadialOptions{
		Width:      width,
		Height:     height,
		Shape:      shape,
		Falloff:    falloff,
		Radius:     radius,
		Thickness:  thickness,
		Rays:       arms,
		Twist:      twist,
		Noise:      noiseAmt,
		InnerColor: coreHex,
		OuterColor: colorHex,
		Alpha:      !opaqueBg,
		Seed:       seed,
	})
	if err != nil {
		return err
	}
	doc := tspkResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texspark"}, Radial: &report}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, shape=%s, alpha=%t, mean=%.4f, peak=%.4f, borderMaxAlpha=%.4f)\n",
			report.Output, report.Width, report.Height, report.Shape, report.Alpha,
			report.MeanIntensity, report.PeakIntensity, report.BorderMaxAlpha)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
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
