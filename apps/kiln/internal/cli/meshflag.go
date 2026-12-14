package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshflagCommand = &command{
	name:    "meshflag",
	summary: "Generate fluttering flags, hanging banners, pennants, tapestries, and guild standards",
	define:  mflgDefine,
}

type mflgResult struct {
	result
	author.MeshFlagReport
}

func mflgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshFlagOptions()
	var (
		outPath    string
		style      string
		height     float64
		flagWidth  float64
		flagHeight float64
		waveAmp    float64
		windColors bool
		poleColor  string
		clothColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "flag `style`: flagpole, banner, pennant, tapestry, or stand")
	fs.Float64Var(&height, "height", defaults.Height, "total pole or prop `height` in meters (> 0)")
	fs.Float64Var(&flagWidth, "flag-width", defaults.FlagWidth, "cloth `width` in meters (0 uses style default: 1.4 flagpole/pennant, 0.8 banner/tapestry/stand)")
	fs.Float64Var(&flagHeight, "flag-height", defaults.FlagHeight, "cloth `height` in meters (0 uses style default: 0.9 flagpole/pennant, 1.8 banner/tapestry/stand)")
	fs.Float64Var(&waveAmp, "wave", defaults.WaveAmp, "sinusoidal cloth ripple `amplitude` (0..1)")
	fs.BoolVar(&windColors, "wind-colors", defaults.WindColors, "write COLOR_0 cloth flutter weights (0 at pinned edge to 1 at free edge)")
	fs.StringVar(&poleColor, "pole-color", defaults.PoleColor, "pole/hardware material `color` in #RRGGBB hex")
	fs.StringVar(&clothColor, "cloth-color", defaults.ClothColor, "cloth material `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshflag takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshflag needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "flagpole", "banner", "pennant", "tapestry", "stand":
		default:
			return usagef("-style must be flagpole, banner, pennant, tapestry, or stand, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(flagWidth) || math.IsInf(flagWidth, 0) || flagWidth < 0 {
			return usagef("-flag-width must be finite and >= 0, got %v", flagWidth)
		}
		if math.IsNaN(flagHeight) || math.IsInf(flagHeight, 0) || flagHeight < 0 {
			return usagef("-flag-height must be finite and >= 0, got %v", flagHeight)
		}
		if math.IsNaN(waveAmp) || math.IsInf(waveAmp, 0) || waveAmp < 0 || waveAmp > 1 {
			return usagef("-wave must be in [0, 1], got %v", waveAmp)
		}

		opts := author.MeshFlagOptions{
			Style:      style,
			Height:     height,
			FlagWidth:  flagWidth,
			FlagHeight: flagHeight,
			WaveAmp:    waveAmp,
			WindColors: windColors,
			PoleColor:  poleColor,
			ClothColor: clothColor,
		}

		rep, err := author.WriteMeshFlagGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflgResult{
			result:         result{Version: jsonVersion, Command: "meshflag"},
			MeshFlagReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2f, flag=%.2fx%.2f, wave=%.2f, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.FlagWidth, rep.FlagHeight, rep.WaveAmp, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
