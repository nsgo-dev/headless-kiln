package meshban

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbankCommand = &clikit.Command{
	Name:    "meshbank",
	Summary: "Generate procedural bank building and vault chamber GLBs (classical, frontier, artdeco, vault, cyberpunk)",
	Define:  mbankDefine,
}

type mbankResult struct {
	clikit.Result
	authormeshbathtub.MeshBankReport
}

func mbankDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBankOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		columns     int
		steps       int
		vaultOpen   float64
		segments    int
		seed        int64
		stoneColor  string
		metalColor  string
		goldColor   string
		glassColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "bank `preset`: classical, frontier, artdeco, vault, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "overall building `width` in meters (> 0; uses preset default when unset)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall building `depth` in meters (> 0; uses preset default when unset)")
	fs.Float64Var(&height, "height", defaults.Height, "overall building `height` in meters (> 0; uses preset default when unset)")
	fs.IntVar(&columns, "columns", defaults.Columns, "column, fin, or vault locking-bolt `count` (2..16; uses preset default when unset)")
	fs.IntVar(&steps, "steps", defaults.Steps, "entry stair `steps` (1..12; uses preset default when unset)")
	fs.Float64Var(&vaultOpen, "vault-open", defaults.VaultOpen, "vault door swing `fraction` in [0, 1] (0=closed, 1=open)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` for columns, arches, and vault door (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural detail variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "stone/brick/concrete structure `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "brushed steel/bronze/tin hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "gilded brass trim and medallion `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted window and atrium glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive ticker/status or boardwalk accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bank takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bank needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classical", "frontier", "artdeco", "vault", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be classical, frontier, artdeco, vault, or cyberpunk, got %q", preset)
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		defW, defD, defH, defCols, defSteps := authormeshbathtub.MeshBankPresetDefaults(preset)
		if !setFlags["width"] {
			width = defW
		}
		if !setFlags["depth"] {
			depth = defD
		}
		if !setFlags["height"] {
			height = defH
		}
		if !setFlags["columns"] {
			columns = defCols
		}
		if !setFlags["steps"] {
			steps = defSteps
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
		if columns < 2 || columns > 16 {
			return clikit.Usagef("-columns must be in [2, 16], got %d", columns)
		}
		if steps < 1 || steps > 12 {
			return clikit.Usagef("-steps must be in [1, 12], got %d", steps)
		}
		if math.IsNaN(vaultOpen) || math.IsInf(vaultOpen, 0) || vaultOpen < 0 || vaultOpen > 1 {
			return clikit.Usagef("-vault-open must be in [0, 1], got %v", vaultOpen)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshbathtub.MeshBankOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Columns:     columns,
			Steps:       steps,
			VaultOpen:   vaultOpen,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			MetalColor:  metalColor,
			GoldColor:   goldColor,
			GlassColor:  glassColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshbathtub.WriteMeshBankGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbankResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbank"},
			MeshBankReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, columns=%d, steps=%d, vaultOpen=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Columns, rep.Steps, rep.VaultOpen, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
