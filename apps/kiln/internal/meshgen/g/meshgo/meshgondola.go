package meshgo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgondolaCommand = &clikit.Command{
	Name:    "meshgondola",
	Summary: "Generate procedural Alpine cable-car gondola, Venetian canal boat, sky-tram, vintage ropeway car, and sci-fi sky-pod GLBs",
	Define:  mgondDefine,
}

type mgondResult struct {
	clikit.Result
	authormeshhydrant.MeshGondolaReport
}

func mgondDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGondolaOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		hangerHeight float64
		cableLength  float64
		seats        int
		segments     int
		seed         int64
		bodyColor    string
		trimColor    string
		glassColor   string
		metalColor   string
		accentColor  string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "gondola `preset`: alpine, venetian, tramway, vintage, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "optional hull or cabin `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "optional hull or cabin `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "optional hull or cabin `height` in meters (0 uses preset default)")
	fs.Float64Var(&hangerHeight, "hanger-height", defaults.HangerHeight, "optional suspension `hanger-height` above cabin roof in meters (0 uses preset default)")
	fs.Float64Var(&cableLength, "cable-length", defaults.CableLength, "optional overhead haul-rope or guideway `cable-length` in meters (0 uses preset default)")
	fs.IntVar(&seats, "seats", defaults.Seats, "optional passenger `seats` count (0 uses preset default, otherwise 2..32)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and hull curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle silhouette variation")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "optional painted cabin or lacquered hull `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "optional trim, upholstery, or beltline `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "optional tinted panoramic glass `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "optional brushed steel hanger, ferro, or carriage `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "optional emissive cabin lamp, bow lantern, or nav-strip `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gondola takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gondola needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "alpine", "venetian", "tramway", "vintage", "scifi":
		default:
			return clikit.Usagef("-preset must be alpine, venetian, tramway, vintage, or scifi, got %q", preset)
		}

		checkNonNeg := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return clikit.Usagef("-%s must be finite and >= 0, got %v", name, v)
			}
			return nil
		}
		if err := checkNonNeg("length", length); err != nil {
			return err
		}
		if err := checkNonNeg("width", width); err != nil {
			return err
		}
		if err := checkNonNeg("height", height); err != nil {
			return err
		}
		if err := checkNonNeg("hanger-height", hangerHeight); err != nil {
			return err
		}
		if err := checkNonNeg("cable-length", cableLength); err != nil {
			return err
		}
		if seats != 0 && (seats < 2 || seats > 32) {
			return clikit.Usagef("-seats must be 0 or in [2, 32], got %d", seats)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshGondolaOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			HangerHeight: hangerHeight,
			CableLength:  cableLength,
			Seats:        seats,
			Segments:     segments,
			Seed:         seed,
			BodyColor:    bodyColor,
			TrimColor:    trimColor,
			GlassColor:   glassColor,
			MetalColor:   metalColor,
			AccentColor:  accentColor,
		}

		rep, err := authormeshhydrant.WriteMeshGondolaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgondResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshgondola"},
			MeshGondolaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, seats=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Seats, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
