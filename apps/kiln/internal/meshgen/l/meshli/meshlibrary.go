package meshli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlibraryCommand = &clikit.Command{
	Name:    "meshlibrary",
	Summary: "Generate procedural Beaux-Arts, Gothic, arcane, modern, and Victorian reading-room library GLBs",
	Define:  mlibDefine,
}

type mlibResult struct {
	clikit.Result
	authormeshlightmap.MeshLibraryReport
}

func mlibDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLibraryOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		columns     int
		steps       int
		shelves     int
		segments    int
		seed        int64
		stoneColor  string
		roofColor   string
		woodColor   string
		glassColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "library `preset`: classical, gothic, arcane, modern, or readingroom")
	fs.Float64Var(&length, "length", defaults.Length, "overall X-axis `length` in meters (> 0; defaults to preset size when unset)")
	fs.Float64Var(&width, "width", defaults.Width, "overall Z-axis `width` in meters (> 0; defaults to preset size when unset)")
	fs.Float64Var(&height, "height", defaults.Height, "overall main wall `height` in meters (> 0; defaults to preset size when unset)")
	fs.IntVar(&columns, "columns", defaults.Columns, "portico/colonnade/buttress/gallery `columns` count (2..16)")
	fs.IntVar(&steps, "steps", defaults.Steps, "entry staircase or terrace `steps` count (1..20)")
	fs.IntVar(&shelves, "shelves", defaults.Shelves, "bookshelf tiers or timber louver density `shelves` (2..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for domes, columns, arches, and lamps (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural and book-row variation")
	fs.StringVar(&stoneColor, "stone-color", "", "limestone/concrete/masonry base `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", "", "copper/slate roof and dome base `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&woodColor, "wood-color", "", "oak/mahogany/timber base `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "window/curtain-glass/skylight `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", "", "lamp/rune/banker-shade emissive accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh library takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh library needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classical", "gothic", "arcane", "modern", "readingroom":
		default:
			return clikit.Usagef("-preset must be classical, gothic, arcane, modern, or readingroom, got %q", preset)
		}

		lengthSet, widthSet, heightSet := false, false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "length":
				lengthSet = true
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})
		defL, defW, defH := authormeshlightmap.MeshLibraryPresetDefaults(preset)
		if !lengthSet {
			length = defL
		}
		if !widthSet {
			width = defW
		}
		if !heightSet {
			height = defH
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if columns < 2 || columns > 16 {
			return clikit.Usagef("-columns must be in [2, 16], got %d", columns)
		}
		if steps < 1 || steps > 20 {
			return clikit.Usagef("-steps must be in [1, 20], got %d", steps)
		}
		if shelves < 2 || shelves > 12 {
			return clikit.Usagef("-shelves must be in [2, 12], got %d", shelves)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshlightmap.MeshLibraryOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Columns:     columns,
			Steps:       steps,
			Shelves:     shelves,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			WoodColor:   woodColor,
			GlassColor:  glassColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshlightmap.WriteMeshLibraryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlibResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshlibrary"},
			MeshLibraryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1fm, columns=%d, steps=%d, shelves=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Columns, rep.Steps, rep.Shelves, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
