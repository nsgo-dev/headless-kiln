package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpowerplantCommand = &clikit.Command{
	Name:    "meshpowerplant",
	Summary: "Generate procedural power plant landmark GLBs (nuclear, thermal, geothermal, solar, fusion)",
	Define:  mpwpDefine,
}

type mpwpResult struct {
	clikit.Result
	authormeshrocket.MeshPowerplantReport
}

func mpwpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshPowerplantOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		towerHeight   float64
		towers        int
		stacks        int
		segments      int
		seed          int64
		concreteColor string
		steelColor    string
		trimColor     string
		warningColor  string
		glowColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "power plant `preset`: nuclear, thermal, geothermal, solar, or fusion")
	fs.Float64Var(&length, "length", defaults.Length, "station footprint `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "station footprint `width` along Z in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "primary tower or stack `height` in meters (> 0)")
	fs.IntVar(&towers, "towers", defaults.Towers, "number of primary cooling `towers`, drums, tanks, or plasma conduits (1..4)")
	fs.IntVar(&stacks, "stacks", defaults.Stacks, "number of exhaust `stacks`, fan cells offset, or switchyard pylons (1..4)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` for towers, domes, and stacks (12..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural variation")
	fs.StringVar(&concreteColor, "concrete-color", "", "concrete or brick base `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&steelColor, "steel-color", "", "industrial steel cladding and pipe `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&trimColor, "trim-color", "", "structural trim, louver, and mirror `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&warningColor, "warning-color", "", "aviation warning stripe and insulator `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive beacon, solar receiver, or plasma `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh powerplant takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh powerplant needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "nuclear", "thermal", "geothermal", "solar", "fusion":
		default:
			return clikit.Usagef("-preset must be nuclear, thermal, geothermal, solar, or fusion, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight <= 0 {
			return clikit.Usagef("-tower-height must be finite and > 0, got %v", towerHeight)
		}
		if towers < 1 || towers > 4 {
			return clikit.Usagef("-towers must be in [1, 4], got %d", towers)
		}
		if stacks < 1 || stacks > 4 {
			return clikit.Usagef("-stacks must be in [1, 4], got %d", stacks)
		}
		if segments < 12 || segments > 64 {
			return clikit.Usagef("-segments must be in [12, 64], got %d", segments)
		}

		opts := authormeshrocket.MeshPowerplantOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			TowerHeight:   towerHeight,
			Towers:        towers,
			Stacks:        stacks,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			SteelColor:    steelColor,
			TrimColor:     trimColor,
			WarningColor:  warningColor,
			GlowColor:     glowColor,
		}

		rep, err := authormeshrocket.WriteMeshPowerplantGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpwpResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshpowerplant"},
			MeshPowerplantReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1fm, towers=%d, stacks=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.TowerHeight, rep.Towers, rep.Stacks,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
