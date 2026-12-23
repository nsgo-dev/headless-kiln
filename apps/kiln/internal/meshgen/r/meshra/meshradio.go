package meshra

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshradioCommand = &clikit.Command{
	Name:    "meshradio",
	Summary: "Generate a procedural vintage cathedral, boombox, military, Bakelite, or ham radio GLB",
	Define:  mradDefine,
}

type mradResult struct {
	clikit.Result
	authormeshrocket.MeshRadioReport
}

func mradDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRadioOptions()
	var (
		outPath       string
		preset        string
		width         float64
		depth         float64
		height        float64
		antennaLength float64
		knobs         int
		dialGlow      float64
		segments      int
		seed          int64
		bodyColor     string
		grilleColor   string
		chromeColor   string
		dialColor     string
		accentColor   string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "radio `preset`: cathedral, boombox, military, bakelite, or ham")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` in metres (0 uses preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "cabinet `depth` in metres (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "cabinet `height` in metres (0 uses preset default)")
	fs.Float64Var(&antennaLength, "antenna-length", defaults.AntennaLength, "whip antenna `length` in metres (0 uses preset default)")
	fs.IntVar(&knobs, "knobs", defaults.Knobs, "number of rotary tuning `knobs` (0 uses preset default, 1..12)")
	fs.Float64Var(&dialGlow, "dial-glow", defaults.DialGlow, "emissive backlit dial and meter `intensity` (0..4, 0 disables glow)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for dial needles, knobs, and switch states")
	fs.StringVar(&bodyColor, "body-color", "", "optional sRGB `#RRGGBB` override for radio cabinet casing")
	fs.StringVar(&grilleColor, "grille-color", "", "optional sRGB `#RRGGBB` override for speaker cloth and perforated grille")
	fs.StringVar(&chromeColor, "chrome-color", "", "optional sRGB `#RRGGBB` override for chrome trims, louvers, and antenna")
	fs.StringVar(&dialColor, "dial-color", "", "optional sRGB `#RRGGBB` override for backlit frequency dial and VU meters")
	fs.StringVar(&accentColor, "accent-color", "", "optional sRGB `#RRGGBB` override for knobs, handset, and trim accents")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh radio takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radio needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cathedral", "boombox", "military", "bakelite", "ham":
		default:
			return clikit.Usagef("-preset must be cathedral, boombox, military, bakelite, or ham, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(antennaLength) || math.IsInf(antennaLength, 0) || antennaLength < 0 {
			return clikit.Usagef("-antenna-length must be finite and >= 0, got %v", antennaLength)
		}
		if knobs < 0 || knobs > 12 {
			return clikit.Usagef("-knobs must be 0 or in [1, 12], got %d", knobs)
		}
		if math.IsNaN(dialGlow) || math.IsInf(dialGlow, 0) || dialGlow < 0 || dialGlow > 4 {
			return clikit.Usagef("-dial-glow must be in [0, 4], got %v", dialGlow)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshrocket.MeshRadioOptions{
			Preset:        preset,
			Width:         width,
			Depth:         depth,
			Height:        height,
			AntennaLength: antennaLength,
			Knobs:         knobs,
			DialGlow:      dialGlow,
			Segments:      segments,
			Seed:          seed,
			BodyColor:     strings.TrimSpace(bodyColor),
			GrilleColor:   strings.TrimSpace(grilleColor),
			ChromeColor:   strings.TrimSpace(chromeColor),
			DialColor:     strings.TrimSpace(dialColor),
			AccentColor:   strings.TrimSpace(accentColor),
		}

		rep, err := authormeshrocket.WriteMeshRadioGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mradResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshradio"},
			MeshRadioReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, knobs=%d, glow=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Knobs, rep.DialGlow,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
