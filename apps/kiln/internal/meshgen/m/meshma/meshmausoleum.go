package meshma

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmausoleumCommand = &clikit.Command{
	Name:    "meshmausoleum",
	Summary: "Generate procedural mausoleum and crypt landmark GLBs (classical, gothic, egyptian, rotunda, ruined)",
	Define:  mmslDefine,
}

type mmslResult struct {
	clikit.Result
	authormeshobservatory.MeshMausoleumReport
}

func mmslDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMausoleumOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		steps       int
		columns     int
		doorOpen    float64
		segments    int
		seed        int64
		stoneColor  string
		roofColor   string
		metalColor  string
		accentColor string
		glowColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "mausoleum `preset`: classical, gothic, egyptian, rotunda, or ruined")
	fs.Float64Var(&width, "width", defaults.Width, "overall footprint `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall footprint `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall landmark `height` in meters (> 0)")
	fs.IntVar(&steps, "steps", defaults.Steps, "stepped plinth `steps` count (1..8)")
	fs.IntVar(&columns, "columns", defaults.Columns, "portico or colonnade `columns` count (2..16)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "crypt door opening `fraction` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and arch curve `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for weathering and variation")
	fs.StringVar(&stoneColor, "stone-color", "", "primary masonry `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&roofColor, "roof-color", "", "roof or dome `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&metalColor, "metal-color", "", "crypt door and ironwork `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&accentColor, "accent-color", "", "trim, gold, moss, or plinth `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive interior or stained-glass `color` in #RRGGBB hex (preset default when empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mausoleum takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mausoleum needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classical", "gothic", "egyptian", "rotunda", "ruined":
		default:
			return clikit.Usagef("-preset must be classical, gothic, egyptian, rotunda, or ruined, got %q", preset)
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
		if steps < 1 || steps > 8 {
			return clikit.Usagef("-steps must be in [1, 8], got %d", steps)
		}
		if columns < 2 || columns > 16 {
			return clikit.Usagef("-columns must be in [2, 16], got %d", columns)
		}
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be in [0, 1], got %v", doorOpen)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshobservatory.MeshMausoleumOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Steps:       steps,
			Columns:     columns,
			DoorOpen:    doorOpen,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshobservatory.WriteMeshMausoleumGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmslResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshmausoleum"},
			MeshMausoleumReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, steps=%d, columns=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Steps, rep.Columns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
