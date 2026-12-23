package meshre

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrefineryCommand = &clikit.Command{
	Name:    "meshrefinery",
	Summary: "Generate procedural industrial refinery GLBs (petrochem, offshore, scifi, smelter, rusted)",
	Define:  mrfnDefine,
}

type mrfnResult struct {
	clikit.Result
	authormeshrocket.MeshRefineryReport
}

func mrfnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRefineryOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		towerHeight float64
		towers      int
		tanks       int
		pipeCount   int
		segments    int
		seed        int64
		steelColor  string
		tankColor   string
		pipeColor   string
		accentColor string
		flameColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "refinery `preset`: petrochem, offshore, scifi, smelter, or rusted")
	fs.Float64Var(&length, "length", defaults.Length, "overall X footprint `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall Z footprint `width` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "tallest tower or flare stack `height` in meters (> 0)")
	fs.IntVar(&towers, "towers", defaults.Towers, "number of cracking or scrubber `towers` (1..8)")
	fs.IntVar(&tanks, "tanks", defaults.Tanks, "number of storage `tanks` or silos (1..8)")
	fs.IntVar(&pipeCount, "pipe-count", defaults.PipeCount, "number of parallel manifold `pipes` (1..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for layout and detail variation")
	fs.StringVar(&steelColor, "steel-color", "", "structural steel `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tankColor, "tank-color", "", "storage tank `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&pipeColor, "pipe-color", "", "manifold piping `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", "", "safety rail and accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&flameColor, "flame-color", "", "emissive flare, plasma, or beacon `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh refinery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh refinery needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "petrochem", "offshore", "scifi", "smelter", "rusted":
		default:
			return clikit.Usagef("-preset must be petrochem, offshore, scifi, smelter, or rusted, got %q", preset)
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
		if towers < 1 || towers > 8 {
			return clikit.Usagef("-towers must be in [1, 8], got %d", towers)
		}
		if tanks < 1 || tanks > 8 {
			return clikit.Usagef("-tanks must be in [1, 8], got %d", tanks)
		}
		if pipeCount < 1 || pipeCount > 12 {
			return clikit.Usagef("-pipe-count must be in [1, 12], got %d", pipeCount)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshrocket.MeshRefineryOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			TowerHeight: towerHeight,
			Towers:      towers,
			Tanks:       tanks,
			PipeCount:   pipeCount,
			Segments:    segments,
			Seed:        seed,
			SteelColor:  steelColor,
			TankColor:   tankColor,
			PipeColor:   pipeColor,
			AccentColor: accentColor,
			FlameColor:  flameColor,
		}

		rep, err := authormeshrocket.WriteMeshRefineryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrfnResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshrefinery"},
			MeshRefineryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.1f, width=%.1f, towerHeight=%.1f, towers=%d, tanks=%d, pipes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.TowerHeight, rep.Towers, rep.Tanks, rep.PipeCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
