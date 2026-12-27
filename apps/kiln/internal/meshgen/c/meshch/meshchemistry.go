package meshch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchemistryCommand = &clikit.Command{
	Name:    "meshchemistry",
	Summary: "Generate procedural chemistry lab distillation glassware, alchemist retort, mad-scientist Tesla fluid, test-tube rack, and bioreactor GLBs",
	Define:  mchmDefine,
}

type mchmResult struct {
	clikit.Result
	authormeshchest.MeshChemistryReport
}

func mchmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshChemistryOptions()
	var (
		outPath     string
		preset      string
		scale       float64
		width       float64
		height      float64
		tubes       int
		flasks      int
		segments    int
		seed        int64
		standColor  string
		glassColor  string
		fluidAColor string
		fluidBColor string
		flameColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "apparatus `style`: distillation, alchemist, madlab, rack, or bioreactor; alchemist is glassware on a board to stand on a table, and kiln gen mesh alchemystand makes the whole bench")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform overall `scale` multiplier (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "bench footprint `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall apparatus `height` in meters (> 0)")
	fs.IntVar(&tubes, "tubes", defaults.Tubes, "test tubes, condenser coil turns, or feed tubes `count` (2..16)")
	fs.IntVar(&flasks, "flasks", defaults.Flasks, "auxiliary flasks or reagent vessels `count` (1..6)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for fluid levels and spark variation")
	fs.StringVar(&standColor, "stand-color", "", "stand, tray, rack, or chassis `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&glassColor, "glass-color", "", "borosilicate laboratory glass `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&fluidAColor, "fluid-a-color", "", "primary chemical reagent A `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&fluidBColor, "fluid-b-color", "", "secondary chemical reagent B `color` in #RRGGBB hex (style default if empty)")
	fs.StringVar(&flameColor, "flame-color", "", "burner flame, coals, plasma arc, or readout `color` in #RRGGBB hex (style default if empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chemistry takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chemistry needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "distillation", "alchemist", "madlab", "rack", "bioreactor":
		default:
			return clikit.Usagef("-style must be distillation, alchemist, madlab, rack, or bioreactor, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if tubes < 2 || tubes > 16 {
			return clikit.Usagef("-tubes must be in [2, 16], got %d", tubes)
		}
		if flasks < 1 || flasks > 6 {
			return clikit.Usagef("-flasks must be in [1, 6], got %d", flasks)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshchest.MeshChemistryOptions{
			Preset:      preset,
			Scale:       scale,
			Width:       width,
			Height:      height,
			Tubes:       tubes,
			Flasks:      flasks,
			Segments:    segments,
			Seed:        seed,
			StandColor:  standColor,
			GlassColor:  glassColor,
			FluidAColor: fluidAColor,
			FluidBColor: fluidBColor,
			FlameColor:  flameColor,
		}

		rep, err := authormeshchest.WriteMeshChemistryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchmResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshchemistry"},
			MeshChemistryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, width=%.2f, height=%.2f, tubes=%d, flasks=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Width, rep.Height, rep.Tubes, rep.Flasks, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
