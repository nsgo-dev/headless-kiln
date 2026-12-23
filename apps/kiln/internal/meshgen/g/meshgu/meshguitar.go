package meshgu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshguitarCommand = &clikit.Command{
	Name:    "meshguitar",
	Summary: "Generate procedural electric, acoustic, flyingv, bass guitar, and medieval lute GLBs",
	Define:  mgtrDefine,
}

type mgtrResult struct {
	clikit.Result
	authormeshhydrant.MeshGuitarReport
}

func mgtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGuitarOptions()
	var (
		outPath     string
		preset      string
		length      float64
		bodyWidth   float64
		bodyDepth   float64
		strCount    int
		frets       int
		stand       bool
		segments    int
		seed        int64
		bodyColor   string
		guardColor  string
		neckColor   string
		chromeColor string
		stringColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "instrument `preset`: electric, acoustic, flyingv, bass, or lute")
	fs.Float64Var(&length, "length", defaults.Length, "overall instrument `length` in meters (0 uses preset default, 0.35..3.00)")
	fs.Float64Var(&bodyWidth, "body-width", defaults.BodyWidth, "body `width` in meters (0 uses preset default, 0.12..1.20)")
	fs.Float64Var(&bodyDepth, "body-depth", defaults.BodyDepth, "body `depth` in meters (0 uses preset default, 0.015..0.50)")
	fs.IntVar(&strCount, "strings", defaults.Strings, "number of `strings` (0 uses preset default, 4..12)")
	fs.IntVar(&frets, "frets", defaults.Frets, "number of `frets` (0 uses preset default, 8..28)")
	fs.BoolVar(&stand, "stand", defaults.Stand, "include a grounded display stand (tubular A-frame or wooden lute cradle)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and radial resolution `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&bodyColor, "body-color", "", "optional `#RRGGBB` hex override for the guitar body or soundboard")
	fs.StringVar(&guardColor, "guard-color", "", "optional `#RRGGBB` hex override for the pickguard, fretboard, or rosette")
	fs.StringVar(&neckColor, "neck-color", "", "optional `#RRGGBB` hex override for the neck, headstock, or lute bowl")
	fs.StringVar(&chromeColor, "chrome-color", "", "optional `#RRGGBB` hex override for pickups, bridge, tuners, and frets")
	fs.StringVar(&stringColor, "string-color", "", "optional `#RRGGBB` hex override for strings and A-frame stand tubing")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh guitar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh guitar needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "electric", "acoustic", "flyingv", "bass", "lute":
		default:
			return clikit.Usagef("-preset must be electric, acoustic, flyingv, bass, or lute, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 0.35 || length > 3.00)) {
			return clikit.Usagef("-length must be 0 or in [0.35, 3.00], got %v", length)
		}
		if math.IsNaN(bodyWidth) || math.IsInf(bodyWidth, 0) || (bodyWidth != 0 && (bodyWidth < 0.12 || bodyWidth > 1.20)) {
			return clikit.Usagef("-body-width must be 0 or in [0.12, 1.20], got %v", bodyWidth)
		}
		if math.IsNaN(bodyDepth) || math.IsInf(bodyDepth, 0) || (bodyDepth != 0 && (bodyDepth < 0.015 || bodyDepth > 0.50)) {
			return clikit.Usagef("-body-depth must be 0 or in [0.015, 0.50], got %v", bodyDepth)
		}
		if strCount != 0 && (strCount < 4 || strCount > 12) {
			return clikit.Usagef("-strings must be 0 or in [4, 12], got %d", strCount)
		}
		if frets != 0 && (frets < 8 || frets > 28) {
			return clikit.Usagef("-frets must be 0 or in [8, 28], got %d", frets)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshGuitarOptions{
			Preset:      preset,
			Length:      length,
			BodyWidth:   bodyWidth,
			BodyDepth:   bodyDepth,
			Strings:     strCount,
			Frets:       frets,
			Stand:       stand,
			Segments:    segments,
			Seed:        seed,
			BodyColor:   bodyColor,
			GuardColor:  guardColor,
			NeckColor:   neckColor,
			ChromeColor: chromeColor,
			StringColor: stringColor,
		}

		rep, err := authormeshhydrant.WriteMeshGuitarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgtrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshguitar"},
			MeshGuitarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, strings=%d, frets=%d, stand=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Strings, rep.Frets, rep.Stand, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
