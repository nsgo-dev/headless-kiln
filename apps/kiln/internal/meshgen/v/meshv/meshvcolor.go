package meshv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshvcolorCommand = &clikit.Command{
	Name:    "meshvcolor",
	Args:    "<input.glb>",
	Summary: "Paint, gradient-fill, material-ID tag, invert or blend GLB COLOR_0 vertex colors",
	Define:  mvclDefine,
}

type mvclResult struct {
	clikit.Result
	authormeshweld.MeshVColorReport
}

func mvclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshVColorOptions()
	var (
		mode     string
		blend    string
		axis     string
		colorA   string
		colorB   string
		power    float64
		mix      float64
		channels string
		outPath  string
		asJSON   bool
	)

	fs.StringVar(&mode, "mode", defaults.Mode, "paint `mode`: solid, gradient, radial, material-id or invert")
	fs.StringVar(&blend, "blend", defaults.Blend, "blend `op` with existing COLOR_0: replace, multiply, add or lerp")
	fs.StringVar(&axis, "axis", defaults.Axis, "gradient `axis`: x, y or z")
	fs.StringVar(&colorA, "color-a", defaults.ColorA, "primary `#RRGGBB` or `#RRGGBBAA` sRGB hex color")
	fs.StringVar(&colorB, "color-b", defaults.ColorB, "secondary `#RRGGBB` or `#RRGGBBAA` sRGB hex color")
	fs.Float64Var(&power, "power", defaults.Power, "gradient curve `exponent` (> 0)")
	fs.Float64Var(&mix, "mix", defaults.Mix, "blend `factor` for multiply, add or lerp (0.0..1.0)")
	fs.StringVar(&channels, "channels", defaults.Channels, "channel write `mask`: non-empty subset of r, g, b, a")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshvcolor takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshvcolor needs -o <output.glb>")
		}
		switch strings.ToLower(strings.TrimSpace(mode)) {
		case "solid", "gradient", "radial", "material-id", "invert":
		default:
			return clikit.Usagef("-mode must be solid, gradient, radial, material-id or invert, got %q", mode)
		}
		switch strings.ToLower(strings.TrimSpace(blend)) {
		case "replace", "multiply", "add", "lerp":
		default:
			return clikit.Usagef("-blend must be replace, multiply, add or lerp, got %q", blend)
		}
		switch strings.ToLower(strings.TrimSpace(axis)) {
		case "x", "y", "z":
		default:
			return clikit.Usagef("-axis must be x, y or z, got %q", axis)
		}
		if math.IsNaN(power) || math.IsInf(power, 0) || power <= 0 {
			return clikit.Usagef("-power must be finite and > 0, got %v", power)
		}
		if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0 || mix > 1 {
			return clikit.Usagef("-mix must be in [0.0, 1.0], got %v", mix)
		}
		if strings.TrimSpace(channels) == "" {
			return clikit.Usagef("-channels must be a non-empty subset of rgba")
		}
		for _, r := range strings.ToLower(strings.TrimSpace(channels)) {
			if r != 'r' && r != 'g' && r != 'b' && r != 'a' {
				return clikit.Usagef("-channels must be a non-empty subset of rgba, got %q", channels)
			}
		}

		opts := authormeshweld.MeshVColorOptions{
			Mode:     mode,
			Blend:    blend,
			Axis:     axis,
			ColorA:   colorA,
			ColorB:   colorB,
			Power:    power,
			Mix:      mix,
			MixSet:   true,
			Channels: channels,
		}

		rep, err := authormeshweld.EditMeshVColorGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mvclResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshvcolor"},
			MeshVColorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (mode=%s, blend=%s, channels=%s, vertices=%d, triangles=%d, mean=%.3f,%.3f,%.3f,%.3f)\n",
				rep.Output, rep.Mode, rep.Blend, rep.Channels, rep.Vertices, rep.Triangles,
				rep.MeanRGBA[0], rep.MeanRGBA[1], rep.MeanRGBA[2], rep.MeanRGBA[3])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
