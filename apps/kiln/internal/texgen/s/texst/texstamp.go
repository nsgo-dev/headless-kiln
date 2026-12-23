package texst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var TexstampCommand = &clikit.Command{
	Name:    "texstamp",
	Args:    "<base-image> <decal-image>",
	Summary: "Composite a decal, logo, stencil or grime overlay onto a texture",
	Define:  tstpDefine,
}

type tstpResult struct {
	clikit.Result
	mediatexthatch.TexStampReport
}

func tstpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		x         float64
		y         float64
		u         float64
		v         float64
		scale     float64
		rotateDeg float64
		opacity   float64
		blendStr  string
		tile      bool
		out       string
		asJSON    bool
	)
	fs.Float64Var(&x, "x", 0, "pixel X center `coord` on base image (mutually exclusive with -u/-v)")
	fs.Float64Var(&y, "y", 0, "pixel Y center `coord` on base image (mutually exclusive with -u/-v)")
	fs.Float64Var(&u, "u", 0.5, "normalized horizontal center `U` in 0..1")
	fs.Float64Var(&v, "v", 0.5, "normalized vertical center `V` in 0..1")
	fs.Float64Var(&scale, "scale", 1.0, "uniform decal `scale` factor (> 0)")
	fs.Float64Var(&rotateDeg, "rotate", 0, "clockwise rotation in `degrees` around stamp center")
	fs.Float64Var(&opacity, "opacity", 1.0, "stamp `opacity` (0..1)")
	fs.StringVar(&blendStr, "blend", string(mediatexthatch.TexStampBlendNormal), "blend `mode` (normal, multiply, screen, overlay or add)")
	fs.BoolVar(&tile, "wrap", false, "wrap out-of-bounds stamp pixels toroidally across opposite texture edges")
	fs.StringVar(&out, "o", "", "output image `file` (required; .png, .jpg or .jpeg)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clikit.Usagef("texstamp takes <base-image> <decal-image>, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texstamp needs -o <output-image>")
		}

		var xSet, ySet, uSet, vSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "x":
				xSet = true
			case "y":
				ySet = true
			case "u":
				uSet = true
			case "v":
				vSet = true
			}
		})
		if (xSet || ySet) && (uSet || vSet) {
			return clikit.Usagef("-x/-y and -u/-v are mutually exclusive")
		}
		if err := tstpCheckFinite("x", x); err != nil {
			return err
		}
		if err := tstpCheckFinite("y", y); err != nil {
			return err
		}
		if err := tstpCheckFinite("u", u); err != nil {
			return err
		}
		if err := tstpCheckFinite("v", v); err != nil {
			return err
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0 and finite, got %v", scale)
		}
		if err := tstpCheckFinite("rotate", rotateDeg); err != nil {
			return err
		}
		if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
			return clikit.Usagef("-opacity must be between 0 and 1, got %v", opacity)
		}

		blend, err := mediatexthatch.ParseTexStampBlend(blendStr)
		if err != nil {
			return clikit.Usagef("-blend: %v", err)
		}

		opts := mediatexthatch.DefaultTexStampOptions()
		if xSet || ySet {
			opts.UseUV = false
			opts.X = x
			opts.Y = y
		} else {
			opts.UseUV = true
			opts.U = u
			opts.V = v
		}
		opts.Scale = scale
		opts.RotateDeg = rotateDeg
		opts.Opacity = opacity
		opts.OpacitySet = true
		opts.Blend = blend
		opts.Tile = tile

		report, err := mediatexthatch.StampTextureFile(args[0], args[1], out, opts)
		if err != nil {
			return err
		}

		doc := tstpResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texstamp"},
			TexStampReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, decal=%dx%d, center=(%.1f,%.1f), blend=%s, opacity=%.2f, touched=%d)\n",
				report.Output, report.BaseWidth, report.BaseHeight, report.DecalWidth, report.DecalHeight,
				report.CenterX, report.CenterY, report.Blend, report.Opacity, report.PixelsTouched)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tstpCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return clikit.Usagef("-%s must be finite, got %v", name, v)
	}
	return nil
}
