package meshma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmainframeCommand = &clikit.Command{
	Name:    "meshmainframe",
	Summary: "Generate procedural retro and sci-fi mainframe computer bank GLBs (ibm360, bunker, vaulttec, pdp, cyberpunk)",
	Define:  mmfrDefine,
}

type mmfrResult struct {
	clikit.Result
	authormeshobservatory.MeshMainframeReport
}

func mmfrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMainframeOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		bays         int
		reels        int
		lights       int
		segments     int
		seed         int64
		chassisColor string
		accentColor  string
		metalColor   string
		glassColor   string
		ledAColor    string
		ledBColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "mainframe `preset`: ibm360, bunker, vaulttec, pdp, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "overall mainframe bank `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall mainframe `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall mainframe `height` in meters (> 0)")
	fs.IntVar(&bays, "bays", defaults.Bays, "number of cabinet `bays` (1..8)")
	fs.IntVar(&reels, "reels", defaults.Reels, "magnetic tape `reels` per tape bay (0..8)")
	fs.IntVar(&lights, "lights", defaults.Lights, "status indicator `lights` per register row (0..64)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for tape reels, dials, and tubes (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for lamp states and reel angles")
	fs.StringVar(&chassisColor, "chassis-color", defaults.ChassisColor, "painted steel cabinet `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "secondary panel, door, and console `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "brushed metal trim, hub, and hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted glass window, CRT, and tube `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&ledAColor, "led-a-color", defaults.LedAColor, "primary emissive LED, CRT trace, or conduit `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&ledBColor, "led-b-color", defaults.LedBColor, "secondary emissive status lamp or filament `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mainframe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mainframe needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ibm360", "bunker", "vaulttec", "pdp", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be ibm360, bunker, vaulttec, pdp, or cyberpunk, got %q", preset)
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
		if bays < 1 || bays > 8 {
			return clikit.Usagef("-bays must be in [1, 8], got %d", bays)
		}
		if reels < 0 || reels > 8 {
			return clikit.Usagef("-reels must be in [0, 8], got %d", reels)
		}
		if lights < 0 || lights > 64 {
			return clikit.Usagef("-lights must be in [0, 64], got %d", lights)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshobservatory.MeshMainframeOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Bays:         bays,
			Reels:        reels,
			Lights:       lights,
			Segments:     segments,
			Seed:         seed,
			ChassisColor: chassisColor,
			AccentColor:  accentColor,
			MetalColor:   metalColor,
			GlassColor:   glassColor,
			LedAColor:    ledAColor,
			LedBColor:    ledBColor,
		}

		rep, err := authormeshobservatory.WriteMeshMainframeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmfrResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshmainframe"},
			MeshMainframeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, bays=%d, reels=%d, lights=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Bays, rep.Reels, rep.Lights, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
