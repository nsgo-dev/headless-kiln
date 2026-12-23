package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpostofficeCommand = &clikit.Command{
	Name:    "meshpostoffice",
	Summary: "Generate procedural post office civic building GLBs (classical, village, frontier, british, modern)",
	Define:  mpstDefine,
}

type mpstResult struct {
	clikit.Result
	authormeshpotion.MeshPostofficeReport
}

func mpstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPostofficeOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		columns     int
		steps       int
		flagpole    bool
		mailboxes   int
		segments    int
		seed        int64
		wallColor   string
		roofColor   string
		trimColor   string
		accentColor string
		glassColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "post office `preset`: classical, village, frontier, british, or modern")
	fs.Float64Var(&width, "width", defaults.Width, "building footprint `width` in meters (0 uses preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building footprint `depth` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "building total `height` in meters (0 uses preset default)")
	fs.IntVar(&columns, "columns", defaults.Columns, "number of portico/porch `columns` or facade piers (2..8)")
	fs.IntVar(&steps, "steps", defaults.Steps, "number of front entrance `steps` (1..8)")
	fs.BoolVar(&flagpole, "flagpole", defaults.Flagpole, "include rooftop/plaza flagpole or telegraph insulator mast")
	fs.IntVar(&mailboxes, "mailboxes", defaults.Mailboxes, "number of curbside/sidewalk `mailboxes` or pillar boxes (0..4)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for columns, domes, and pillar boxes (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall masonry/timber `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof slate/metal/shingle `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "cornice, column, and trim `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "mailbox, fascia, and signage accent `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "lit window and glazing `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh postoffice takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh postoffice needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classical", "village", "frontier", "british", "modern":
		default:
			return clikit.Usagef("-preset must be classical, village, frontier, british, or modern, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if columns < 2 || columns > 8 {
			return clikit.Usagef("-columns must be in [2, 8], got %d", columns)
		}
		if steps < 1 || steps > 8 {
			return clikit.Usagef("-steps must be in [1, 8], got %d", steps)
		}
		if mailboxes < 0 || mailboxes > 4 {
			return clikit.Usagef("-mailboxes must be in [0, 4], got %d", mailboxes)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshpotion.MeshPostofficeOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Columns:     columns,
			Steps:       steps,
			Flagpole:    flagpole,
			Mailboxes:   mailboxes,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			RoofColor:   roofColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
			GlassColor:  glassColor,
		}

		rep, err := authormeshpotion.WriteMeshPostofficeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpstResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshpostoffice"},
			MeshPostofficeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, cols=%d, steps=%d, mailboxes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Columns, rep.Steps, rep.Mailboxes,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
