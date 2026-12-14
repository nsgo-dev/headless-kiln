package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texstatsCommand = &command{
	name:    "texstats",
	args:    "<input.png>",
	summary: "Inspect game texture dimensions, block alignment, alpha usage, seamlessness, VRAM and budget gates",
	define:  tstsDefine,
}

type tstsResult struct {
	result
	media.TexStatsReport
}

func tstsDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		maxSize      int
		requirePOT   bool
		requireSq    bool
		requireMul4  bool
		requireOpaq  bool
		maxSeamError float64
		asJSON       bool
	)
	fs.IntVar(&maxSize, "max-size", 0, "maximum allowed texture width or height in `pixels` (0 disables)")
	fs.BoolVar(&requirePOT, "require-pot", false, "fail if width or height is not a power of two")
	fs.BoolVar(&requireSq, "require-square", false, "fail if width does not equal height")
	fs.BoolVar(&requireMul4, "require-mul4", false, "fail if width or height is not a multiple of 4 (required for BCn/ETC2 block compression)")
	fs.BoolVar(&requireOpaq, "require-opaque", false, "fail if the texture contains any non-opaque pixels")
	fs.Float64Var(&maxSeamError, "max-seam-error", 0, "maximum allowed wrap-edge seam error in `[0,1]` (0 disables)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texstats takes one image <input.png>, got %d arguments", len(args))
		}
		if maxSize < 0 {
			return usagef("-max-size must be >= 0, got %d", maxSize)
		}
		if math.IsNaN(maxSeamError) || math.IsInf(maxSeamError, 0) || maxSeamError < 0 || maxSeamError > 1 {
			return usagef("-max-seam-error must be in [0, 1], got %v", maxSeamError)
		}

		opts := media.TexStatsOptions{
			MaxSize:            maxSize,
			RequirePOT:         requirePOT,
			RequireSquare:      requireSq,
			RequireMultipleOf4: requireMul4,
			RequireOpaque:      requireOpaq,
			MaxSeamError:       maxSeamError,
		}

		report, err := media.InspectTexStatsFile(args[0], opts)
		if err != nil {
			return err
		}

		doc := tstsResult{
			result:         result{Version: jsonVersion, Command: "texstats"},
			TexStatsReport: report,
		}
		if !report.Pass {
			doc.Error = strings.Join(report.Violations, "; ")
		}
		if !asJSON {
			tstsPrintReport(a, report)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func tstsPrintReport(a *app, r media.TexStatsReport) {
	verdict := "PASS"
	if !r.Pass {
		verdict = "FAIL"
	}
	fmt.Fprintf(a.stdout, "%s: %s (%dx%d, aspect=%.3f, pot=%t, square=%t, mul4=%t, file=%d B)\n",
		r.Input, verdict, r.Width, r.Height, r.AspectRatio, r.IsPowerOfTwo, r.IsSquare, r.IsMultipleOf4, r.FileBytes)
	fmt.Fprintf(a.stdout, "  alpha=%s (opaque=%.1f%%, transparent=%.1f%%), grayscale=%t, colors=%d, meanLuma=%.4f, seamError=%.4f\n",
		r.AlphaKind, r.OpaqueFraction*100.0, r.TransparentFraction*100.0, r.IsGrayscale, r.UniqueColors, r.MeanLuma, r.SeamError)
	fmt.Fprintf(a.stdout, "  vram (with mipmaps): RGBA8=%d B, BC7=%d B, BC1=%d B, ASTC6x6=%d B\n",
		r.VRAM.RGBA8Bytes, r.VRAM.BC7Bytes, r.VRAM.BC1Bytes, r.VRAM.ASTC6x6Bytes)
	for _, v := range r.Violations {
		fmt.Fprintf(a.stdout, "  violation: %s\n", v)
	}
}
