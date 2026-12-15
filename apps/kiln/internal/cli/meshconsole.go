package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshconsoleCommand = &command{
	name:    "meshconsole",
	summary: "Generate procedural control console GLBs (bridge, nuclear, studio, radar, retro)",
	define:  mcnsDefine,
}

type mcnsResult struct {
	result
	author.MeshConsoleReport
}

func mcnsDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshConsoleOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		screens      int
		buttons      int
		faders       int
		segments     int
		seed         int64
		chassisColor string
		trimColor    string
		screenColor  string
		ledAColor    string
		ledBColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "console `preset`: bridge, nuclear, studio, radar, or retro")
	fs.Float64Var(&width, "width", defaults.Width, "overall console `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall console `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall console `height` in meters (> 0)")
	fs.IntVar(&screens, "screens", defaults.Screens, "number of monitors, radar scopes, or dial/VU `screens` (0..6)")
	fs.IntVar(&buttons, "buttons", defaults.Buttons, "number of backlit buttons, keys, or EQ `buttons` (0..96)")
	fs.IntVar(&faders, "faders", defaults.Faders, "number of faders, throttle levers, switches, or `faders` (0..32)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curvature `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for control and indicator variation")
	fs.StringVar(&chassisColor, "chassis-color", "", "console chassis/desk `color` in #RRGGBB hex (defaults to preset palette)")
	fs.StringVar(&trimColor, "trim-color", "", "brushed metal trim, bezel, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&screenColor, "screen-color", "", "emissive display, CRT, or gauge backlight `color` in #RRGGBB hex")
	fs.StringVar(&ledAColor, "led-a-color", "", "primary emissive indicator/SCRAM `color` in #RRGGBB hex")
	fs.StringVar(&ledBColor, "led-b-color", "", "secondary emissive indicator/status `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshconsole takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshconsole needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bridge", "nuclear", "studio", "radar", "retro":
		default:
			return usagef("-preset must be bridge, nuclear, studio, radar, or retro, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if screens < 0 || screens > 6 {
			return usagef("-screens must be in [0, 6], got %d", screens)
		}
		if buttons < 0 || buttons > 96 {
			return usagef("-buttons must be in [0, 96], got %d", buttons)
		}
		if faders < 0 || faders > 32 {
			return usagef("-faders must be in [0, 32], got %d", faders)
		}
		if segments < 8 || segments > 64 {
			return usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := author.MeshConsoleOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Screens:      screens,
			Buttons:      buttons,
			Faders:       faders,
			Segments:     segments,
			Seed:         seed,
			ChassisColor: chassisColor,
			TrimColor:    trimColor,
			ScreenColor:  screenColor,
			LedAColor:    ledAColor,
			LedBColor:    ledBColor,
		}

		rep, err := author.WriteMeshConsoleGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnsResult{
			result:            result{Version: jsonVersion, Command: "meshconsole"},
			MeshConsoleReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, screens=%d, buttons=%d, faders=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Screens, rep.Buttons, rep.Faders, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
