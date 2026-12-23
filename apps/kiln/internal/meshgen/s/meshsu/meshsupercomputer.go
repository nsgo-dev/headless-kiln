package meshsu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsupercomputerCommand = &clikit.Command{
	Name:    "meshsupercomputer",
	Summary: "Generate procedural supercomputer centerpiece GLBs (cray, quantum, exascale, aicore, nasa)",
	Define:  mspcDefine,
}

type mspcResult struct {
	clikit.Result
	authormeshtelevision.MeshSupercomputerReport
}

func mspcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshSupercomputerOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		height       float64
		columns      int
		stages       int
		cables       int
		segments     int
		seed         int64
		chassisColor string
		accentColor  string
		goldColor    string
		benchColor   string
		glowColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "supercomputer `preset`: cray, quantum, exascale, aicore, or nasa")
	fs.Float64Var(&radius, "radius", defaults.Radius, "footprint `radius` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (> 0)")
	fs.IntVar(&columns, "columns", defaults.Columns, "number of cabinet `columns` or rack bays (4..24)")
	fs.IntVar(&stages, "stages", defaults.Stages, "number of thermal `stages`, blade tiers, or lattice rings (2..10)")
	fs.IntVar(&cables, "cables", defaults.Cables, "number of coaxial `cables`, cooling hoses, or data conduits (0..48)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for status light and cable variation")
	fs.StringVar(&chassisColor, "chassis-color", defaults.ChassisColor, "anodized chassis and frame `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "glossy trim panel and armor `color` in #RRGGBB hex")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "polished gold/copper stage and busbar `color` in #RRGGBB hex")
	fs.StringVar(&benchColor, "bench-color", defaults.BenchColor, "leather bench and console pad `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive LED, coolant, and AI core `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh supercomputer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh supercomputer needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cray", "quantum", "exascale", "aicore", "nasa":
		default:
			return clikit.Usagef("-preset must be cray, quantum, exascale, aicore, or nasa, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if columns < 4 || columns > 24 {
			return clikit.Usagef("-columns must be in [4, 24], got %d", columns)
		}
		if stages < 2 || stages > 10 {
			return clikit.Usagef("-stages must be in [2, 10], got %d", stages)
		}
		if cables < 0 || cables > 48 {
			return clikit.Usagef("-cables must be in [0, 48], got %d", cables)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshtelevision.MeshSupercomputerOptions{
			Preset:       preset,
			Radius:       radius,
			Height:       height,
			Columns:      columns,
			Stages:       stages,
			Cables:       cables,
			Segments:     segments,
			Seed:         seed,
			ChassisColor: chassisColor,
			AccentColor:  accentColor,
			GoldColor:    goldColor,
			BenchColor:   benchColor,
			GlowColor:    glowColor,
		}

		rep, err := authormeshtelevision.WriteMeshSupercomputerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspcResult{
			Result:                  clikit.Result{Version: clikit.JSONVersion, Command: "meshsupercomputer"},
			MeshSupercomputerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, height=%.2f, columns=%d, stages=%d, cables=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Height, rep.Columns, rep.Stages, rep.Cables, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
