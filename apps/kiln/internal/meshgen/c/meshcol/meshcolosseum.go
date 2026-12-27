package meshcol

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcolosseumCommand = &clikit.Command{
	Name:    "meshcolosseum",
	Summary: "Generate procedural Roman colosseum, ruined arena, Greek theater, tournament tilt-ring, and sci-fi holo-stadium GLBs",
	Define:  mclsDefine,
}

type mclsResult struct {
	clikit.Result
	authormeshdam.MeshColosseumReport
}

func mclsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshColosseumOptions()
	var (
		outPath     string
		preset      string
		radiusX     float64
		radiusZ     float64
		height      float64
		tiers       int
		bays        int
		seatRows    int
		damage      float64
		seed        int64
		stoneColor  string
		sandColor   string
		trimColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "colosseum `style`: roman, ruined, greek, tournament, or scifi; kiln gen mesh arena makes simpler fighting arenas, and kiln gen kit forum the arches, columns and chariots of a Roman forum")
	fs.Float64Var(&radiusX, "radius-x", defaults.RadiusX, "outer semi-major `radius` along X in meters (> 0)")
	fs.Float64Var(&radiusZ, "radius-z", defaults.RadiusZ, "outer semi-minor `radius` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall outer wall or roof `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", defaults.Tiers, "stacked facade `tiers` (1..5)")
	fs.IntVar(&bays, "bays", defaults.Bays, "radial arcade `bays` around the perimeter (8..64)")
	fs.IntVar(&seatRows, "seat-rows", defaults.SeatRows, "interior stepped seating `rows` (3..24)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "ruined collapse and rubble `factor` (0..1)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "outer facade travertine/marble/armor `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&sandColor, "sand-color", defaults.SandColor, "arena floor sand/orchestra/energy `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "interior seating stone/timber/deck `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "imperial box, banner, bronze, or neon `color` in #RRGGBB hex (default depends on style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh colosseum takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh colosseum needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "roman", "ruined", "greek", "tournament", "scifi":
		default:
			return clikit.Usagef("-style must be roman, ruined, greek, tournament, or scifi, got %q", preset)
		}

		if math.IsNaN(radiusX) || math.IsInf(radiusX, 0) || radiusX <= 0 {
			return clikit.Usagef("-radius-x must be finite and > 0, got %v", radiusX)
		}
		if math.IsNaN(radiusZ) || math.IsInf(radiusZ, 0) || radiusZ <= 0 {
			return clikit.Usagef("-radius-z must be finite and > 0, got %v", radiusZ)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if tiers < 1 || tiers > 5 {
			return clikit.Usagef("-tiers must be in [1, 5], got %d", tiers)
		}
		if bays < 8 || bays > 64 {
			return clikit.Usagef("-bays must be in [8, 64], got %d", bays)
		}
		if seatRows < 3 || seatRows > 24 {
			return clikit.Usagef("-seat-rows must be in [3, 24], got %d", seatRows)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return clikit.Usagef("-damage must be finite and in [0, 1], got %v", damage)
		}

		opts := authormeshdam.MeshColosseumOptions{
			Preset:      preset,
			RadiusX:     radiusX,
			RadiusZ:     radiusZ,
			Height:      height,
			Tiers:       tiers,
			Bays:        bays,
			SeatRows:    seatRows,
			Damage:      damage,
			Seed:        seed,
			StoneColor:  stoneColor,
			SandColor:   sandColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshdam.WriteMeshColosseumGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclsResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshcolosseum"},
			MeshColosseumReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radii=%.1fx%.1fm, height=%.1fm, tiers=%d, bays=%d, rows=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.RadiusX, rep.RadiusZ, rep.Height, rep.Tiers, rep.Bays, rep.SeatRows,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
