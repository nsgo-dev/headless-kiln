package meshta

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtaxiCommand = &clikit.Command{
	Name:    "meshtaxi",
	Summary: "Generate procedural urban taxi GLBs (nyc, london, tokyo, tuktuk, hovercab)",
	Define:  mtaxDefine,
}

type mtaxResult struct {
	clikit.Result
	authormeshtelevision.MeshTaxiReport
}

func mtaxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTaxiOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		roofSign    bool
		checkered   bool
		segments    int
		seed        int64
		paintColor  string
		trimColor   string
		chromeColor string
		tireColor   string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "taxi `preset`: nyc, london, tokyo, tuktuk, or hovercab")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (0 uses preset default)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "wheel or hover-pod `radius` in meters (0 uses preset default)")
	fs.BoolVar(&roofSign, "roof-sign", defaults.RoofSign, "include illuminated rooftop TAXI / FOR HIRE / lantern / holo-beacon sign")
	fs.BoolVar(&checkered, "checkered", defaults.Checkered, "include side checkered beltline or roofline accent trim")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, lamps, and pods (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle vehicle detail variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "body paint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim and checkered dark `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "chrome bumper, grille, and rim `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "tire rubber `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive roof sign and accent light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh taxi takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh taxi needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "nyc", "london", "tokyo", "tuktuk", "hovercab":
		default:
			return clikit.Usagef("-preset must be nyc, london, tokyo, tuktuk, or hovercab, got %q", preset)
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
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius < 0 {
			return clikit.Usagef("-wheel-radius must be finite and >= 0, got %v", wheelRadius)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshtelevision.MeshTaxiOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			RoofSign:    roofSign,
			Checkered:   checkered,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			TrimColor:   trimColor,
			ChromeColor: chromeColor,
			TireColor:   tireColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshtelevision.WriteMeshTaxiGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtaxResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshtaxi"},
			MeshTaxiReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, roofSign=%t, checkered=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.RoofSign, rep.Checkered, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
