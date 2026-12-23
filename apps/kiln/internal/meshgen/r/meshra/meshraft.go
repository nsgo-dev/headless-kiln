package meshra

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshraftCommand = &clikit.Command{
	Name:    "meshraft",
	Summary: "Generate procedural survival, river, tactical, emergency, and bamboo raft GLBs (castaway, whitewater, zodiac, liferaft, bamboo)",
	Define:  mrftDefine,
}

type mrftResult struct {
	clikit.Result
	authormeshrocket.MeshRaftReport
}

func mrftDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRaftOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		logCount    int
		tubeRadius  float64
		sail        bool
		cargo       bool
		segments    int
		seed        int64
		hullColor   string
		ropeColor   string
		sailColor   string
		accentColor string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "raft `preset`: castaway, whitewater, zodiac, liferaft, or bamboo")
	fs.Float64Var(&length, "length", defaults.Length, "overall raft `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall raft beam `width` in meters (> 0)")
	fs.IntVar(&logCount, "log-count", defaults.LogCount, "number of hull logs, bamboo culms, or deck slats `count` (3..16)")
	fs.Float64Var(&tubeRadius, "tube-radius", defaults.TubeRadius, "log or inflatable pontoon tube `radius` in meters (> 0)")
	fs.BoolVar(&sail, "sail", defaults.Sail, "include mast/sail, weather canopy, bow dodger, or deck shelter")
	fs.BoolVar(&cargo, "cargo", defaults.Cargo, "include cargo props, paddles, steering oars, or outboard motor")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve tessellation `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic variation")
	fs.StringVar(&hullColor, "hull-color", "", "optional hull log/tube sRGB `#RRGGBB` color override")
	fs.StringVar(&ropeColor, "rope-color", "", "optional rope lashing/grab-line sRGB `#RRGGBB` color override")
	fs.StringVar(&sailColor, "sail-color", "", "optional sailcloth/canopy/deck sRGB `#RRGGBB` color override")
	fs.StringVar(&accentColor, "accent-color", "", "optional crate/oar/motor accent sRGB `#RRGGBB` color override")
	fs.StringVar(&lightColor, "light-color", "", "optional emissive rescue strobe/lantern sRGB `#RRGGBB` color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh raft takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh raft needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "castaway", "whitewater", "zodiac", "liferaft", "bamboo":
		default:
			return clikit.Usagef("-preset must be castaway, whitewater, zodiac, liferaft, or bamboo, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if logCount < 3 || logCount > 16 {
			return clikit.Usagef("-log-count must be in [3, 16], got %d", logCount)
		}
		if math.IsNaN(tubeRadius) || math.IsInf(tubeRadius, 0) || tubeRadius <= 0 {
			return clikit.Usagef("-tube-radius must be finite and > 0, got %v", tubeRadius)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshrocket.MeshRaftOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			LogCount:    logCount,
			TubeRadius:  tubeRadius,
			Sail:        sail,
			Cargo:       cargo,
			Segments:    segments,
			Seed:        seed,
			HullColor:   hullColor,
			RopeColor:   ropeColor,
			SailColor:   sailColor,
			AccentColor: accentColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshrocket.WriteMeshRaftGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrftResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshraft"},
			MeshRaftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, logs=%d, sail=%t, cargo=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.LogCount, rep.Sail, rep.Cargo, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
