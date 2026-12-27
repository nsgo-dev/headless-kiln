package meshcon

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshconsoleCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshconsole",
	Summary: "Generate procedural control console GLBs (bridge, nuclear, studio, radar, retro), and command-center console desks for a bridge, a bunker and a security room",
	Define:  mcnsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"bridge-desk", "bridge"}, {"bunker", "bunker"}, {"security", "security"}},
	Command: mcnsdCommand,
})

type mcnsResult struct {
	clikit.Result
	authormeshdam.MeshConsoleReport
}

func mcnsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshConsoleOptions()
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
	fs.StringVar(&preset, "style", defaults.Preset, "console `style`: bridge, nuclear, studio, radar, or retro; kiln gen mesh radarconsole is the full version of radar and kiln gen mesh mixingboard of studio; kiln gen mesh cyberdesk is the full version of security")
	fs.Float64Var(&width, "width", defaults.Width, "overall console `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall console `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall console `height` in meters (> 0)")
	fs.IntVar(&screens, "screens", defaults.Screens, "number of monitors, radar scopes, or dial/VU `screens` (0..6)")
	fs.IntVar(&buttons, "buttons", defaults.Buttons, "number of backlit buttons, keys, or EQ `buttons` (0..96)")
	fs.IntVar(&faders, "faders", defaults.Faders, "number of faders, throttle levers, switches, or `faders` (0..32)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curvature `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for control and indicator variation")
	fs.StringVar(&chassisColor, "chassis-color", "", "console chassis/desk `color` in #RRGGBB hex (defaults to style palette)")
	fs.StringVar(&trimColor, "trim-color", "", "brushed metal trim, bezel, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&screenColor, "screen-color", "", "emissive display, CRT, or gauge backlight `color` in #RRGGBB hex")
	fs.StringVar(&ledAColor, "led-a-color", "", "primary emissive indicator/SCRAM `color` in #RRGGBB hex")
	fs.StringVar(&ledBColor, "led-b-color", "", "secondary emissive indicator/status `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh console takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh console needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bridge", "nuclear", "studio", "radar", "retro":
		default:
			return clikit.Usagef("-style must be bridge, nuclear, studio, radar, or retro, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if screens < 0 || screens > 6 {
			return clikit.Usagef("-screens must be in [0, 6], got %d", screens)
		}
		if buttons < 0 || buttons > 96 {
			return clikit.Usagef("-buttons must be in [0, 96], got %d", buttons)
		}
		if faders < 0 || faders > 32 {
			return clikit.Usagef("-faders must be in [0, 32], got %d", faders)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshdam.MeshConsoleOptions{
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

		rep, err := authormeshdam.WriteMeshConsoleGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnsResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshconsole"},
			MeshConsoleReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, screens=%d, buttons=%d, faders=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Screens, rep.Buttons, rep.Faders, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
