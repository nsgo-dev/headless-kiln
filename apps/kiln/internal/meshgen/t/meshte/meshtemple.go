package meshte

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtempleCommand = &clikit.Command{
	Name:    "meshtemple",
	Summary: "Generate procedural Greek, Mayan, Egyptian, East Asian, and ruined temple landmark GLBs",
	Define:  mtmpDefine,
}

type mtmpResult struct {
	clikit.Result
	authormeshuvcopy.MeshTempleReport
}

func mtmpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTempleOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		columnsX    int
		columnsZ    int
		steps       int
		damage      float64
		segments    int
		seed        int64
		stoneColor  string
		roofColor   string
		trimColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "temple `preset`: greek, mayan, egyptian, asian, or ruined")
	fs.Float64Var(&length, "length", defaults.Length, "temple `length` along Z in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "temple `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall temple `height` in meters (> 0)")
	fs.IntVar(&columnsX, "columns-x", defaults.ColumnsX, "column count across width `N` (2..16)")
	fs.IntVar(&columnsZ, "columns-z", defaults.ColumnsZ, "column count along length `N` (2..24)")
	fs.IntVar(&steps, "steps", defaults.Steps, "platform or terrace step count `N` (1..12)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "weathering and ruin `damage` factor in [0, 1]")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for columns and round details (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for ruin and overgrowth placement")
	fs.StringVar(&stoneColor, "stone-color", "", "masonry stone `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&roofColor, "roof-color", "", "roof tile or cap `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&trimColor, "trim-color", "", "bronze, gold, lacquer, or moss trim `color` in #RRGGBB hex (preset default if empty)")
	fs.StringVar(&accentColor, "accent-color", "", "altar, brazier, or ornamental accent `color` in #RRGGBB hex (preset default if empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh temple takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh temple needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "greek", "mayan", "egyptian", "asian", "ruined":
		default:
			return clikit.Usagef("-preset must be greek, mayan, egyptian, asian, or ruined, got %q", preset)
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
		if columnsX < 2 || columnsX > 16 {
			return clikit.Usagef("-columns-x must be in [2, 16], got %d", columnsX)
		}
		if columnsZ < 2 || columnsZ > 24 {
			return clikit.Usagef("-columns-z must be in [2, 24], got %d", columnsZ)
		}
		if steps < 1 || steps > 12 {
			return clikit.Usagef("-steps must be in [1, 12], got %d", steps)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return clikit.Usagef("-damage must be finite and in [0, 1], got %v", damage)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTempleOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			ColumnsX:    columnsX,
			ColumnsZ:    columnsZ,
			Steps:       steps,
			Damage:      damage,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTempleGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtmpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshtemple"},
			MeshTempleReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, cols=%dx%d, steps=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Height, rep.Length, rep.ColumnsX, rep.ColumnsZ, rep.Steps, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
