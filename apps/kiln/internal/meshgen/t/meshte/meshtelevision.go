package meshte

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtelevisionCommand = &clikit.Command{
	Name:    "meshtelevision",
	Summary: "Generate procedural television and CCTV monitor stack GLBs (vintage, crt80s, oled, spaceage, stack)",
	Define:  mtlvDefine,
}

type mtlvResult struct {
	clikit.Result
	authormeshtelevision.MeshTelevisionReport
}

func mtlvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTelevisionOptions()
	var (
		outPath      string
		preset       string
		width        float64
		height       float64
		depth        float64
		screenOn     bool
		antenna      bool
		legs         bool
		segments     int
		seed         int64
		cabinetColor string
		bezelColor   string
		chromeColor  string
		screenColor  string
		glowColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "television `preset`: vintage, crt80s, oled, spaceage, or stack")
	fs.Float64Var(&width, "width", defaults.Width, "override overall `width` in meters (0 uses preset default, else 0.05..20)")
	fs.Float64Var(&height, "height", defaults.Height, "override overall `height` in meters (0 uses preset default, else 0.05..20)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "override overall `depth` in meters (0 uses preset default, else 0.05..20)")
	fs.BoolVar(&screenOn, "screen-on", defaults.ScreenOn, "enable glowing emissive screen phosphor and power indicator")
	fs.BoolVar(&antenna, "antenna", defaults.Antenna, "add rabbit-ear / dipole television antenna")
	fs.BoolVar(&legs, "legs", defaults.Legs, "add splayed legs, pedestal stand, rubber feet, or rack base")
	fs.IntVar(&segments, "segments", defaults.Segments, "curved screen, dial, and cylinder tessellation `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for dial, antenna, and stack variation")
	fs.StringVar(&cabinetColor, "cabinet-color", "", "override main cabinet `color` in #RRGGBB hex")
	fs.StringVar(&bezelColor, "bezel-color", "", "override bezel, controls, and cable `color` in #RRGGBB hex")
	fs.StringVar(&chromeColor, "chrome-color", "", "override chrome, brass, and aluminum hardware `color` in #RRGGBB hex")
	fs.StringVar(&screenColor, "screen-color", "", "override dark screen glass `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", "", "override emissive screen glow `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh television takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh television needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "vintage", "crt80s", "oled", "spaceage", "stack":
		default:
			return clikit.Usagef("-preset must be vintage, crt80s, oled, spaceage, or stack, got %q", preset)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < 0.05 || width > 20) {
			return clikit.Usagef("-width must be 0 or in [0.05, 20], got %v", width)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < 0.05 || height > 20) {
			return clikit.Usagef("-height must be 0 or in [0.05, 20], got %v", height)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.05 || depth > 20) {
			return clikit.Usagef("-depth must be 0 or in [0.05, 20], got %v", depth)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshtelevision.MeshTelevisionOptions{
			Preset:       preset,
			Width:        width,
			Height:       height,
			Depth:        depth,
			ScreenOn:     screenOn,
			Antenna:      antenna,
			Legs:         legs,
			Segments:     segments,
			Seed:         seed,
			CabinetColor: cabinetColor,
			BezelColor:   bezelColor,
			ChromeColor:  chromeColor,
			ScreenColor:  screenColor,
			GlowColor:    glowColor,
		}

		rep, err := authormeshtelevision.WriteMeshTelevisionGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtlvResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshtelevision"},
			MeshTelevisionReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, screenOn=%t, antenna=%t, legs=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.ScreenOn, rep.Antenna, rep.Legs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
