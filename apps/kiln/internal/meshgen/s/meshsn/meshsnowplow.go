package meshsn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsnowplowCommand = &clikit.Command{
	Name:    "meshsnowplow",
	Summary: "Generate procedural winter snowplow and snow-clearing vehicle GLBs (highway, snowcat, blower, pickup, arctic)",
	Define:  msnpDefine,
}

type msnpResult struct {
	clikit.Result
	authormeshsplit.MeshSnowplowReport
}

func msnpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSnowplowOptions()
	var (
		outPath    string
		preset     string
		length     float64
		width      float64
		height     float64
		bladeWidth float64
		bladeAngle float64
		bladeLift  float64
		segments   int
		seed       int64
		paintColor string
		bladeColor string
		steelColor string
		tireColor  string
		glassColor string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "vehicle `style`: highway, snowcat, blower, pickup, or arctic; kiln gen mesh snowcat is the full version of snowcat")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (0 = style default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (0 = style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (0 = style default)")
	fs.Float64Var(&bladeWidth, "blade-width", defaults.BladeWidth, "front plow blade or auger `width` in meters (0 = style default)")
	fs.Float64Var(&bladeAngle, "blade-angle", defaults.BladeAngle, "blade yaw or chute `angle` in degrees (-45..45)")
	fs.Float64Var(&bladeLift, "blade-lift", defaults.BladeLift, "front blade `lift` height in meters (0..1.2)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, rollers, and beacons (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware detail variation")
	fs.StringVar(&paintColor, "paint-color", "", "painted cab and hopper `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&bladeColor, "blade-color", "", "snowplow blade or auger `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&steelColor, "steel-color", "", "chassis and hydraulic steel `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&tireColor, "tire-color", "", "tires and grouser tracks `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted cab glass `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive strobe and headlight `color` in #RRGGBB hex (empty = style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh snowplow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh snowplow needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "highway", "snowcat", "blower", "pickup", "arctic":
		default:
			return clikit.Usagef("-style must be highway, snowcat, blower, pickup, or arctic, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(bladeWidth) || math.IsInf(bladeWidth, 0) || bladeWidth < 0 {
			return clikit.Usagef("-blade-width must be finite and >= 0, got %v", bladeWidth)
		}
		if math.IsNaN(bladeAngle) || math.IsInf(bladeAngle, 0) || bladeAngle < -45 || bladeAngle > 45 {
			return clikit.Usagef("-blade-angle must be in [-45, 45], got %v", bladeAngle)
		}
		if math.IsNaN(bladeLift) || math.IsInf(bladeLift, 0) || bladeLift < 0 || bladeLift > 1.2 {
			return clikit.Usagef("-blade-lift must be in [0, 1.2], got %v", bladeLift)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshsplit.MeshSnowplowOptions{
			Preset:     preset,
			Length:     length,
			Width:      width,
			Height:     height,
			BladeWidth: bladeWidth,
			BladeAngle: bladeAngle,
			BladeLift:  bladeLift,
			Segments:   segments,
			Seed:       seed,
			PaintColor: paintColor,
			BladeColor: bladeColor,
			SteelColor: steelColor,
			TireColor:  tireColor,
			GlassColor: glassColor,
			LightColor: lightColor,
		}

		rep, err := authormeshsplit.WriteMeshSnowplowGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msnpResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshsnowplow"},
			MeshSnowplowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, blade=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.BladeWidth, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
