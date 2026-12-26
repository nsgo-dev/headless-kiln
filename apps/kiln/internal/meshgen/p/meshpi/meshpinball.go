package meshpi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpinballCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpinball",
	Summary: "Generate procedural pinball machine and tabletop bagatelle GLBs (arcade, retro, scifi, horror, tabletop, classic, modern, vintage)",
	Define:  mpnbDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"classic", "classic"}, {"modern", "modern"}, {"vintage", "vintage"}},
	Command: mpnbpCommand,
})

type mpnbResult struct {
	clikit.Result
	authormeshpotion.MeshPinballReport
}

func mpnbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPinballOptions()
	var (
		outPath        string
		preset         string
		length         float64
		width          float64
		height         float64
		playfieldSlope float64
		bumpers        int
		ramps          int
		segments       int
		seed           int64
		cabinetColor   string
		chromeColor    string
		playfieldColor string
		neonAColor     string
		neonBColor     string
		asJSON         bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "pinball `style`: arcade, retro, scifi, horror, or tabletop")
	fs.Float64Var(&length, "length", defaults.Length, "cabinet `length` along Z in meters (0 uses style default, else 0.30..3.00)")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` along X in meters (0 uses style default, else 0.20..2.00)")
	fs.Float64Var(&height, "height", defaults.Height, "overall machine `height` in meters (0 uses style default, else 0.10..3.00)")
	fs.Float64Var(&playfieldSlope, "playfield-slope", defaults.PlayfieldSlope, "playfield incline `degrees` (0 uses style default, else 2.0..20.0)")
	fs.IntVar(&bumpers, "bumpers", defaults.Bumpers, "number of playfield pop `bumpers` or tabletop pockets (1..8)")
	fs.IntVar(&ramps, "ramps", defaults.Ramps, "number of elevated playfield `ramps` (0..3)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for curved parts (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for playfield layout variation")
	fs.StringVar(&cabinetColor, "cabinet-color", defaults.CabinetColor, "cabinet and backbox `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "chrome legs, rails, plunger, and pinball `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&playfieldColor, "playfield-color", defaults.PlayfieldColor, "playfield deck `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&neonAColor, "neon-a", defaults.NeonAColor, "primary emissive translight and bumper `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&neonBColor, "neon-b", defaults.NeonBColor, "secondary emissive score display and accent `color` in #RRGGBB hex (empty = style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pinball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pinball needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arcade", "retro", "scifi", "horror", "tabletop":
		default:
			return clikit.Usagef("-style must be arcade, retro, scifi, horror, or tabletop, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 || (length > 0 && (length < 0.30 || length > 3.00)) {
			return clikit.Usagef("-length must be 0 or in [0.30, 3.00], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (width > 0 && (width < 0.20 || width > 2.00)) {
			return clikit.Usagef("-width must be 0 or in [0.20, 2.00], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < 0.10 || height > 3.00)) {
			return clikit.Usagef("-height must be 0 or in [0.10, 3.00], got %v", height)
		}
		if math.IsNaN(playfieldSlope) || math.IsInf(playfieldSlope, 0) || playfieldSlope < 0 || (playfieldSlope > 0 && (playfieldSlope < 2.0 || playfieldSlope > 20.0)) {
			return clikit.Usagef("-playfield-slope must be 0 or in [2.0, 20.0], got %v", playfieldSlope)
		}
		if bumpers < 1 || bumpers > 8 {
			return clikit.Usagef("-bumpers must be in [1, 8], got %d", bumpers)
		}
		if ramps < 0 || ramps > 3 {
			return clikit.Usagef("-ramps must be in [0, 3], got %d", ramps)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshpotion.MeshPinballOptions{
			Preset:         preset,
			Length:         length,
			Width:          width,
			Height:         height,
			PlayfieldSlope: playfieldSlope,
			Bumpers:        bumpers,
			Ramps:          ramps,
			Segments:       segments,
			Seed:           seed,
			CabinetColor:   cabinetColor,
			ChromeColor:    chromeColor,
			PlayfieldColor: playfieldColor,
			NeonAColor:     neonAColor,
			NeonBColor:     neonBColor,
		}

		rep, err := authormeshpotion.WriteMeshPinballGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpnbResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshpinball"},
			MeshPinballReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, slope=%.1f, bumpers=%d, ramps=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.PlayfieldSlope, rep.Bumpers, rep.Ramps, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
