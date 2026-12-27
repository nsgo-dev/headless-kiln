package texl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexlavaCommand = &clikit.Command{
	Name:    "texlava",
	Summary: "Synthesize seamless tileable volcanic lava: magma, cracked basalt crust and an emissive map of its molten fissures, or five PBR maps of glowing magma fissures, ropey pahoehoe folds and a glassy obsidian flow",
	Define:  tlvaDefine,
	Out:     clikit.OutByStyle,
}

type tlvaResult struct {
	clikit.Result
	mediatexmagic.TexLavaReport
}

// tlvaVariants are the generators merged into gen tex lava.
var tlvaVariants = []clikit.Variant{tlvfvVariant}

func tlvaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		modeStr      string
		scale        int
		heat         float64
		warp         float64
		crust        float64
		emissiveOnly bool
		heightMap    bool
		seed         int64
		out          string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediatexmagic.DefaultTexLavaWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediatexmagic.MinTexLavaDim, mediatexmagic.MaxTexLavaDim))
	fs.IntVar(&height, "height", mediatexmagic.DefaultTexLavaHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediatexmagic.MinTexLavaDim, mediatexmagic.MaxTexLavaDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediatexmagic.MinTexLavaDim, mediatexmagic.MaxTexLavaDim)
	fs.StringVar(&modeStr, "style", string(mediatexmagic.DefaultTexLavaMode), "lava `style` ("+strings.Join(mediatexmagic.ListTexLavaModes(), ", ")+")")
	fs.IntVar(&scale, "scale", mediatexmagic.DefaultTexLavaScale, fmt.Sprintf("integer periodic cell `frequency` for seamless tiling (%d..%d)", mediatexmagic.MinTexLavaScale, mediatexmagic.MaxTexLavaScale))
	fs.Float64Var(&heat, "heat", mediatexmagic.DefaultTexLavaHeat, fmt.Sprintf("molten glow fraction and blackbody temperature `intensity` (%g..%g)", mediatexmagic.MinTexLavaHeat, mediatexmagic.MaxTexLavaHeat))
	fs.Float64Var(&warp, "warp", mediatexmagic.DefaultTexLavaWarp, fmt.Sprintf("organic domain-warp `turbulence` distorting crust plates (%g..%g)", mediatexmagic.MinTexLavaWarp, mediatexmagic.MaxTexLavaWarp))
	fs.Float64Var(&crust, "crust", mediatexmagic.DefaultTexLavaCrustWidth, fmt.Sprintf("cooled dark basalt crust `thickness` (%g..%g)", mediatexmagic.MinTexLavaCrustWidth, mediatexmagic.MaxTexLavaCrustWidth))
	fs.BoolVar(&emissiveOnly, "emissive", false, "output pure emissive map (black cooled crust, vivid glowing magma veins)")
	fs.BoolVar(&heightMap, "heightmap", false, "output grayscale heightmap (raised basalt plates, recessed molten fissures)")
	fs.Int64Var(&seed, "seed", mediatexmagic.DefaultTexLavaSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "output lava texture PNG `file`; with a style other than "+strings.Join(mediatexmagic.ListTexLavaModes(), ", ")+", "+clikit.PBRMapsAlsoUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", tlvaVariants...)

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
			return clikit.Usagef("gen tex lava takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex lava requires -o <output.png>")
		}
		if emissiveOnly && heightMap {
			return clikit.Usagef("-emissive and -heightmap are mutually exclusive")
		}

		mode, err := mediatexmagic.ParseTexLavaMode(modeStr)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(mediatexmagic.ListTexLavaModes(), tlvaVariants...), ", "), modeStr)
		}
		if err := tlvaCheckIntRange("width", width, mediatexmagic.MinTexLavaDim, mediatexmagic.MaxTexLavaDim); err != nil {
			return err
		}
		if err := tlvaCheckIntRange("height", height, mediatexmagic.MinTexLavaDim, mediatexmagic.MaxTexLavaDim); err != nil {
			return err
		}
		if err := tlvaCheckIntRange("scale", scale, mediatexmagic.MinTexLavaScale, mediatexmagic.MaxTexLavaScale); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("heat", heat, mediatexmagic.MinTexLavaHeat, mediatexmagic.MaxTexLavaHeat); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("warp", warp, mediatexmagic.MinTexLavaWarp, mediatexmagic.MaxTexLavaWarp); err != nil {
			return err
		}
		if err := tlvaCheckFloatRange("crust", crust, mediatexmagic.MinTexLavaCrustWidth, mediatexmagic.MaxTexLavaCrustWidth); err != nil {
			return err
		}

		opts := mediatexmagic.TexLavaOptions{
			Width:        width,
			Height:       height,
			Mode:         mode,
			Scale:        scale,
			Heat:         heat,
			Warp:         warp,
			WarpSet:      true,
			CrustWidth:   crust,
			EmissiveOnly: emissiveOnly,
			HeightMap:    heightMap,
			Seed:         seed,
		}

		report, err := mediatexmagic.GenerateTexLavaFile(out, opts)
		if err != nil {
			return err
		}

		doc := tlvaResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texlava"},
			TexLavaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, scale=%d, heat=%.2f, molten=%.4f, seam=%.4f)\n",
				report.Output, report.Width, report.Height, report.Mode, report.Scale, report.Heat,
				report.MoltenFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlvaCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlvaCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
