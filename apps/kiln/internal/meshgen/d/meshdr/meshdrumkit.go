package meshdr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdrumkitCommand = &clikit.Command{
	Name:    "meshdrumkit",
	Summary: "Generate procedural acoustic, heavy-metal, jazz, electronic, and taiko drum kit GLBs",
	Define:  mdrmDefine,
}

type mdrmResult struct {
	clikit.Result
	authormeshfiretruck.MeshDrumkitReport
}

func mdrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDrumkitOptions()
	var (
		outPath     string
		preset      string
		scale       float64
		bassRadius  float64
		toms        int
		cymbals     int
		throne      bool
		segments    int
		seed        int64
		shellColor  string
		headColor   string
		chromeColor string
		cymbalColor string
		seatColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "drum kit `style`: rock, metal, jazz, electronic, or taiko; kiln gen mesh taiko is the full version of taiko")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall kit `scale` multiplier (> 0)")
	fs.Float64Var(&bassRadius, "bass-radius", defaults.BassRadius, "bass or main drum `radius` in meters (0 uses style default)")
	fs.IntVar(&toms, "toms", defaults.Toms, "number of `toms` or secondary drums (0 uses style default, 1..8)")
	fs.IntVar(&cymbals, "cymbals", defaults.Cymbals, "number of `cymbals` including hi-hat (0 uses style default, 1..8)")
	fs.BoolVar(&throne, "throne", defaults.Throne, "include cushioned drummer throne or performer stool")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for drum shells and cymbals (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware and stick variation")
	fs.StringVar(&shellColor, "shell-color", defaults.ShellColor, "drum shell or barrel `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&headColor, "head-color", defaults.HeadColor, "drumhead, mesh, or hide `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "chrome hardware, rack, or trestle `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&cymbalColor, "cymbal-color", defaults.CymbalColor, "spun-bronze cymbal or brass `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "throne leather, rope, or accent `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh drumkit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh drumkit needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "rock", "metal", "jazz", "electronic", "taiko":
		default:
			return clikit.Usagef("-style must be rock, metal, jazz, electronic, or taiko, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(bassRadius) || math.IsInf(bassRadius, 0) || bassRadius < 0 {
			return clikit.Usagef("-bass-radius must be finite and >= 0, got %v", bassRadius)
		}
		if toms < 0 || toms > 8 {
			return clikit.Usagef("-toms must be in [0, 8], got %d", toms)
		}
		if cymbals < 0 || cymbals > 8 {
			return clikit.Usagef("-cymbals must be in [0, 8], got %d", cymbals)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshfiretruck.MeshDrumkitOptions{
			Preset:      preset,
			Scale:       scale,
			BassRadius:  bassRadius,
			Toms:        toms,
			Cymbals:     cymbals,
			Throne:      throne,
			Segments:    segments,
			Seed:        seed,
			ShellColor:  shellColor,
			HeadColor:   headColor,
			ChromeColor: chromeColor,
			CymbalColor: cymbalColor,
			SeatColor:   seatColor,
		}

		rep, err := authormeshfiretruck.WriteMeshDrumkitGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdrmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshdrumkit"},
			MeshDrumkitReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, bass=%.2f, toms=%d, cymbals=%d, throne=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.BassRadius, rep.Toms, rep.Cymbals, rep.Throne, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
