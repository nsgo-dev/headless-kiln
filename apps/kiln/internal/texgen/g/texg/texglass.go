package texg

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/s/texst"
)

var TexglassCommand = &clikit.Command{
	Name:    "texglass",
	Summary: "Synthesize one seamless tileable texture of raindrop-streaked window glass, frosted privacy glass, fluted reeded glass or shattered tempered glass, its colour or its normal or height map with -normal-map or -heightmap, or a wall of glass blocks as five PBR maps; kiln gen tex stainedglass makes leaded church windows",
	Define:  tglsDefine,
	Out:     clikit.OutByStyle,
}

type tglsResult struct {
	clikit.Result
	mediatexheight2normal.TexGlassReport
}

func tglsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width     int
		height    int
		modeStr   string
		scale     int
		density   float64
		phase     float64
		tint      string
		normalMap bool
		heightMap bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.IntVar(&width, "width", mediatexheight2normal.DefaultTexGlassWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexheight2normal.MinTexGlassDim, mediatexheight2normal.MaxTexGlassDim))
	fs.IntVar(&height, "height", mediatexheight2normal.DefaultTexGlassHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexheight2normal.MinTexGlassDim, mediatexheight2normal.MaxTexGlassDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexheight2normal.MinTexGlassDim, mediatexheight2normal.MaxTexGlassDim)
	fs.StringVar(&modeStr, "mode", string(mediatexheight2normal.DefaultTexGlassMode), "glass synthesis `mode` ("+strings.Join(mediatexheight2normal.ListTexGlassModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexheight2normal.DefaultTexGlassScale, fmt.Sprintf("integer periodic droplet, flute, or cell `frequency` (%d..%d)", mediatexheight2normal.MinTexGlassScale, mediatexheight2normal.MaxTexGlassScale))
	fs.Float64Var(&density, "density", mediatexheight2normal.DefaultTexGlassDensity, fmt.Sprintf("droplet, frost, or crack `density` (%g..%g)", mediatexheight2normal.MinTexGlassDensity, mediatexheight2normal.MaxTexGlassDensity))
	fs.Float64Var(&phase, "phase", mediatexheight2normal.DefaultTexGlassPhase, "periodic downward rain-scroll `phase` in [0, 1) where 0 and 1 match identically")
	fs.StringVar(&tint, "tint", mediatexheight2normal.DefaultTexGlassTint, "glass `#RRGGBB` hex tint color")
	fs.BoolVar(&normalMap, "normal-map", false, "output tangent-space RGB refraction normal map instead of tinted glass albedo")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale height/roughness map instead of tinted glass albedo")
	fs.Int64Var(&seed, "seed", mediatexheight2normal.DefaultTexGlassSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output glass texture PNG `file`; with -mode "+strings.Join(clikit.VariantValues(nil, texst.GlassBlocks), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "mode", texst.GlassBlocks)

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
			return clikit.Usagef("gen tex glass takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex glass requires -o <output.png>")
		}
		if normalMap && heightMap {
			return clikit.Usagef("gen tex glass cannot combine -normal-map and -heightmap")
		}

		mode, err := mediatexheight2normal.ParseTexGlassMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexheight2normal.ListTexGlassModes(), texst.GlassBlocks), ", "), modeStr)
		}
		if err := tglsCheckIntRange("width", width, mediatexheight2normal.MinTexGlassDim, mediatexheight2normal.MaxTexGlassDim); err != nil {
			return err
		}
		if err := tglsCheckIntRange("height", height, mediatexheight2normal.MinTexGlassDim, mediatexheight2normal.MaxTexGlassDim); err != nil {
			return err
		}
		if err := tglsCheckIntRange("scale", scale, mediatexheight2normal.MinTexGlassScale, mediatexheight2normal.MaxTexGlassScale); err != nil {
			return err
		}
		if err := tglsCheckFloatRange("density", density, mediatexheight2normal.MinTexGlassDensity, mediatexheight2normal.MaxTexGlassDensity); err != nil {
			return err
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mediatexheight2normal.TexGlassOptions{
			Width:     width,
			Height:    height,
			Mode:      mode,
			Scale:     scale,
			Density:   density,
			Phase:     phase,
			Tint:      tint,
			NormalMap: normalMap,
			HeightMap: heightMap,
			Seed:      seed,
		}

		report, err := mediatexheight2normal.GenerateTexGlassFile(out, opts)
		if err != nil {
			return err
		}

		doc := tglsResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texglass"},
			TexGlassReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, phase=%.3f, normalMap=%t, heightmap=%t, meanLum=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale,
				report.Phase, report.NormalMap, report.HeightMap, report.MeanLuminance, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tglsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tglsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
