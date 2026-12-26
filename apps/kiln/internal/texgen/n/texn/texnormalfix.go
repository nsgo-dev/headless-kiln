package texn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexnormalfixCommand = &clikit.Command{
	Name:    "texnormalfix",
	Args:    "<normal.png>",
	Summary: "Repair, renormalize, scale strength, flip OpenGL/DirectX axes, reconstruct BC5 Z, and unpack DXT5nm normal maps",
	Note:    "To invert the green channel and change nothing else, use kiln texchannel -flip-y, which neither renormalizes nor drops the alpha channel.",
	Define:  clikit.OneInput(tnfxDefine),
}

type tnfxResult struct {
	clikit.Result
	mediatexpixelscale.TexNormalFixReport
}

func tnfxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexpixelscale.DefaultTexNormalFixOptions()
	var (
		inPath       string
		outPath      string
		strength     float64
		flipX        bool
		flipY        bool
		reconstructZ bool
		unpackDXT5nm bool
		clampZ       float64
		renormalize  bool
		keepAlpha    bool
		asJSON       bool
	)

	fs.StringVar(&inPath, "in", "", "input tangent-space normal map PNG or JPEG `file` (the same as the argument)")
	fs.StringVar(&outPath, "o", "", "output repaired normal map PNG or JPEG `file` (required)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "normal slope `multiplier` (>=0; 0 flattens to neutral 128,128,255)")
	fs.BoolVar(&flipX, "flip-x", defaults.FlipX, "negate normal X (red) channel")
	fs.BoolVar(&flipY, "flip-y", defaults.FlipY, "negate normal Y (green) channel for OpenGL/DirectX conversion")
	fs.BoolVar(&reconstructZ, "reconstruct-z", defaults.ReconstructZ, "reconstruct blue Z channel from RG via sqrt(max(0, 1 - x^2 - y^2)) for BC5/ATI2 maps")
	fs.BoolVar(&unpackDXT5nm, "unpack-dxt5nm", defaults.UnpackDXT5nm, "unpack DXT5nm AG->RG swizzled normal map and reconstruct Z")
	fs.Float64Var(&clampZ, "clamp-z", defaults.ClampZ, "minimum Z `value` in [0, 1] before renormalization")
	fs.BoolVar(&renormalize, "renormalize", defaults.Renormalize, "normalize (nx, ny, nz) to unit length")
	fs.BoolVar(&keepAlpha, "keep-alpha", defaults.KeepAlpha, "keep the input's alpha channel, such as a height map packed with the normals, instead of writing an opaque image")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func([]string) error {
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texnormalfix requires -o <fixed.png>")
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
			return clikit.Usagef("-strength must be finite and >= 0, got %v", strength)
		}
		if math.IsNaN(clampZ) || math.IsInf(clampZ, 0) || clampZ < 0 || clampZ > 1 {
			return clikit.Usagef("-clamp-z must be finite and between 0 and 1, got %v", clampZ)
		}
		if keepAlpha && unpackDXT5nm {
			return clikit.Usagef("-unpack-dxt5nm reads X from the alpha channel, so there is no alpha for -keep-alpha to keep")
		}

		opts := mediatexpixelscale.TexNormalFixOptions{
			Strength:     strength,
			FlipX:        flipX,
			FlipY:        flipY,
			ReconstructZ: reconstructZ,
			UnpackDXT5nm: unpackDXT5nm,
			ClampZ:       clampZ,
			Renormalize:  renormalize,
			KeepAlpha:    keepAlpha,
		}

		report, err := mediatexpixelscale.TexNormalFixFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tnfxResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texnormalfix"},
			TexNormalFixReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, strength=%.2f, flipX=%t, flipY=%t, reconstructZ=%t, unpackDxt5nm=%t, nonUnit=%d, negZ=%d, len=%.3f->%.3f, avgZ=%.3f)\n",
				report.Output, report.Width, report.Height, report.Strength,
				report.FlipX, report.FlipY, report.ReconstructZ, report.UnpackDXT5nm,
				report.NonUnitBefore, report.NegativeZBefore,
				report.AvgLenBefore, report.AvgLenAfter, report.AvgZAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
