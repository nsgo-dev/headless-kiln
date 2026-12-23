package meshfo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfortressCommand = &clikit.Command{
	Name:    "meshfortress",
	Summary: "Generate procedural Vauban star-fort, coastal sea-fort, timber stockade, dwarven stronghold, and sci-fi shield citadel GLBs",
	Define:  mfrtDefine,
}

type mfrtResult struct {
	clikit.Result
	authormeshglobe.MeshFortressReport
}

func mfrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshFortressOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		wallHeight   float64
		bastionCount int
		bastionDepth float64
		towers       bool
		segments     int
		seed         int64
		wallColor    string
		trimColor    string
		roofColor    string
		accentColor  string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "fortress `preset`: starfort, seafort, stockade, stronghold, or scifi")
	fs.Float64Var(&radius, "radius", defaults.Radius, "main perimeter `radius` in meters (> 0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "curtain wall `height` in meters (> 0)")
	fs.IntVar(&bastionCount, "bastions", defaults.BastionCount, "number of corner `bastions` or casemate bays (3..12)")
	fs.Float64Var(&bastionDepth, "bastion-depth", defaults.BastionDepth, "outward bastion projection `depth` in meters (> 0)")
	fs.BoolVar(&towers, "towers", defaults.Towers, "add corner watchtowers, bartizans, or perimeter turret pylons")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical towers, walls, and spires (6..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall masonry/concrete/timber/alloy `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "rampart deck, courtyard, and trim `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof, turret, and gate `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive brazier, shield-emitter, beacon, or banner `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh fortress takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh fortress needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "starfort", "seafort", "stockade", "stronghold", "scifi":
		default:
			return clikit.Usagef("-preset must be starfort, seafort, stockade, stronghold, or scifi, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(wallHeight) || math.IsInf(wallHeight, 0) || wallHeight <= 0 {
			return clikit.Usagef("-wall-height must be finite and > 0, got %v", wallHeight)
		}
		if bastionCount < 3 || bastionCount > 12 {
			return clikit.Usagef("-bastions must be in [3, 12], got %d", bastionCount)
		}
		if math.IsNaN(bastionDepth) || math.IsInf(bastionDepth, 0) || bastionDepth <= 0 {
			return clikit.Usagef("-bastion-depth must be finite and > 0, got %v", bastionDepth)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		opts := authormeshglobe.MeshFortressOptions{
			Preset:       preset,
			Radius:       radius,
			WallHeight:   wallHeight,
			BastionCount: bastionCount,
			BastionDepth: bastionDepth,
			Towers:       towers,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			TrimColor:    trimColor,
			RoofColor:    roofColor,
			AccentColor:  accentColor,
		}

		rep, err := authormeshglobe.WriteFortressGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrtResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshfortress"},
			MeshFortressReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, wallHeight=%.2f, bastions=%d, towers=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.WallHeight, rep.BastionCount, rep.Towers,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
