package cmdv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var VtxcolorCommand = &clikit.Command{
	Name:    "vtxcolor",
	Args:    "<input.glb>",
	Summary: "Paint procedural vertex color attributes (height, radial, slope, noise, solid, checker) into glTF COLOR_0 for game shaders, wind weights and blend masks",
	Define:  vtxcolDefine,
}

type vtxcolResult struct {
	clikit.Result
	authormeshcolorbake.VtxColorReport
}

func vtxcolDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr    string
		channelStr string
		blendStr   string
		opacity    float64
		axisStr    string
		colorAStr  string
		colorBStr  string
		scale      float64
		power      float64
		contrast   float64
		invert     bool
		seed       int64
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&modeStr, "mode", string(authormeshcolorbake.VtxColorModeHeight), "procedural mask `mode`: height, radial, slope, noise, solid or checker")
	fs.StringVar(&channelStr, "channel", string(authormeshcolorbake.VtxColorChannelRGBA), "target COLOR_0 `channel`: rgba, rgb, r, g, b or a")
	fs.StringVar(&blendStr, "blend", string(authormeshcolorbake.VtxColorBlendReplace), "blend `mode` against existing COLOR_0: replace, multiply, add or lerp")
	fs.Float64Var(&opacity, "opacity", authormeshcolorbake.DefaultVtxColorOpacity, "blend `opacity` in [0, 1]")
	fs.StringVar(&axisStr, "axis", string(authormeshcolorbake.VtxColorAxisY), "axis `name` for height, radial and slope modes: x, y or z")
	fs.StringVar(&colorAStr, "color-a", authormeshcolorbake.DefaultVtxColorHexA, "hex `color` at mask t=0 (#RGB, #RGBA, #RRGGBB or #RRGGBBAA)")
	fs.StringVar(&colorBStr, "color-b", authormeshcolorbake.DefaultVtxColorHexB, "hex `color` at mask t=1 (#RGB, #RGBA, #RRGGBB or #RRGGBBAA)")
	fs.Float64Var(&scale, "scale", authormeshcolorbake.DefaultVtxColorScale, "spatial frequency `scale` (> 0) for noise and checker modes")
	fs.Float64Var(&power, "power", authormeshcolorbake.DefaultVtxColorPower, "gamma curve `exponent` (> 0) applied to the mask")
	fs.Float64Var(&contrast, "contrast", authormeshcolorbake.DefaultVtxColorContrast, "contrast `multiplier` around 0.5 (>= 0)")
	fs.BoolVar(&invert, "invert", false, "invert mask values (1 - t) before power and contrast")
	fs.Int64Var(&seed, "seed", authormeshcolorbake.DefaultVtxColorSeed, "deterministic `seed` for -mode noise")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("vtxcolor takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("vtxcolor needs -o <output.glb>")
		}

		mode, err := authormeshcolorbake.ParseVtxColorMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		channel, err := authormeshcolorbake.ParseVtxColorChannel(channelStr)
		if err != nil {
			return clikit.Usagef("-channel: %v", err)
		}
		blend, err := authormeshcolorbake.ParseVtxColorBlend(blendStr)
		if err != nil {
			return clikit.Usagef("-blend: %v", err)
		}
		axis, err := authormeshcolorbake.ParseVtxColorAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
			return clikit.Usagef("-opacity must be in [0, 1], got %v", opacity)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0, got %v", scale)
		}
		if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
			return clikit.Usagef("-power must be > 0, got %v", power)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < 0 {
			return clikit.Usagef("-contrast must be >= 0, got %v", contrast)
		}

		colorA, err := authormeshcolorbake.ParseVtxColorHex(colorAStr)
		if err != nil {
			return clikit.Usagef("-color-a: %v", err)
		}
		colorB, err := authormeshcolorbake.ParseVtxColorHex(colorBStr)
		if err != nil {
			return clikit.Usagef("-color-b: %v", err)
		}

		var colorASet, colorBSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "color-a":
				colorASet = true
			case "color-b":
				colorBSet = true
			}
		})

		opts := authormeshcolorbake.DefaultVtxColorOptions()
		opts.Mode = mode
		opts.Channel = channel
		opts.Blend = blend
		opts.Opacity = opacity
		opts.OpacitySet = true
		opts.Axis = axis
		opts.ColorA = colorA
		opts.ColorASet = colorASet
		opts.ColorB = colorB
		opts.ColorBSet = colorBSet
		opts.Scale = scale
		opts.Power = power
		opts.Contrast = contrast
		opts.ContrastSet = true
		opts.Invert = invert
		opts.Seed = seed

		rep, err := authormeshcolorbake.PaintVtxColorGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := vtxcolResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "vtxcolor"},
			VtxColorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d prims, mode=%s, channel=%s, blend=%s, meanRGBA=[%.3f %.3f %.3f %.3f])\n",
				rep.Output, rep.Vertices, rep.Primitives, rep.Mode, rep.Channel, rep.Blend,
				rep.MeanRGBA[0], rep.MeanRGBA[1], rep.MeanRGBA[2], rep.MeanRGBA[3])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
