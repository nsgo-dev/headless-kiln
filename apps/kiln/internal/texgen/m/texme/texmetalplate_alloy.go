package texme

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

// tmtpAlloyPatterns maps the -pattern values of gen tex metalplate that draw what kiln gen tex metal drew, before it was merged into metalplate, to that command's -pattern values.
var tmtpAlloyPatterns = map[string]mediatexnormal2height.TexMetalPattern{
	"brushed":         mediatexnormal2height.TexMetalBrushed,
	"diamond-plate":   mediatexnormal2height.TexMetalDiamondPlate,
	"zinc-corrugated": mediatexnormal2height.TexMetalCorrugated,
	"riveted-hull":    mediatexnormal2height.TexMetalRiveted,
	"hex-mesh":        mediatexnormal2height.TexMetalHexMesh,
}

// tmtpAlloyNames are the keys of tmtpAlloyPatterns in kiln gen tex metal's order of its patterns.
var tmtpAlloyNames = []string{"brushed", "diamond-plate", "zinc-corrugated", "riveted-hull", "hex-mesh"}

// tmtpAlloyOnly are the metalplate flags that only the patterns in tmtpAlloyPatterns read.
var tmtpAlloyOnly = []string{"tint", "scale", "wear"}

// tmtpPlateOnly are the metalplate flags that the patterns in tmtpAlloyPatterns reject.
var tmtpPlateOnly = []string{"rows", "cols", "seam", "rivets", "rust", "scratches", "base-color", "rust-color", "out-height", "out-roughness", "out-metallic"}

type tmtlResult struct {
	clikit.Result
	mediatexnormal2height.TexMetalReport
}

// tmtpAlloyArgs are the metalplate flags the patterns in tmtpAlloyPatterns read.
type tmtpAlloyArgs struct {
	pattern, mode, tint, out string
	width, height, scale     int
	wear                     float64
	seed                     int64
	asJSON                   bool
}

// tmtlRun draws the -pattern values in tmtpAlloyPatterns with the generator kiln gen tex metal ran before it was merged into metalplate: its -preset is -tint and its -heightmap is -mode height, and -tint, -scale and -wear take its defaults when unset.
func tmtlRun(a *clikit.IO, set map[string]bool, v tmtpAlloyArgs) error {
	for _, name := range tmtpPlateOnly {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -pattern %s", name, v.pattern)
		}
	}
	var heightMap bool
	switch v.mode {
	case "albedo":
	case "height":
		heightMap = true
	default:
		return clikit.Usagef("-mode must be albedo or height with -pattern %s, got %q", v.pattern, v.mode)
	}
	presetStr, scale, wear := v.tint, v.scale, v.wear
	if !set["tint"] {
		presetStr = string(mediatexnormal2height.DefaultTexMetalPreset)
	}
	if !set["scale"] {
		scale = mediatexnormal2height.DefaultTexMetalScale
	}
	if !set["wear"] {
		wear = mediatexnormal2height.DefaultTexMetalWear
	}
	preset, err := mediatexnormal2height.ParseTexMetalPreset(presetStr)
	if err != nil {
		return clikit.Usagef("-tint: %v", err)
	}
	if err := tmtlCheckIntRange("width", v.width, mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim); err != nil {
		return err
	}
	if err := tmtlCheckIntRange("height", v.height, mediatexnormal2height.MinTexMetalDim, mediatexnormal2height.MaxTexMetalDim); err != nil {
		return err
	}
	if err := tmtlCheckIntRange("scale", scale, mediatexnormal2height.MinTexMetalScale, mediatexnormal2height.MaxTexMetalScale); err != nil {
		return err
	}
	if err := tmtlCheckFloatRange("wear", wear, mediatexnormal2height.MinTexMetalWear, mediatexnormal2height.MaxTexMetalWear); err != nil {
		return err
	}

	opts := mediatexnormal2height.TexMetalOptions{
		Width:     v.width,
		Height:    v.height,
		Pattern:   tmtpAlloyPatterns[v.pattern],
		Preset:    preset,
		Scale:     scale,
		Wear:      wear,
		HeightMap: heightMap,
		Seed:      v.seed,
	}

	report, err := mediatexnormal2height.GenerateTexMetalFile(v.out, opts)
	if err != nil {
		return err
	}

	doc := tmtlResult{
		Result:         clikit.Result{Version: clikit.JSONVersion, Command: "texmetalplate"},
		TexMetalReport: report,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, preset=%s, scale=%d, heightmap=%v, luma=%.4f, contrast=%.4f)\n",
			report.Output, report.Width, report.Height, report.Pattern, report.Preset, report.Scale,
			report.HeightMap, report.MeanLuminance, report.ContrastStdDev)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func tmtlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmtlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
