package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpooltableCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpooltable",
	Summary: "Generate procedural billiard, pool, snooker, barbox, and carom table GLBs (classic, snooker, barbox, modern, carom, pub, tournament snooker, chrome modern)",
	Define:  mpltDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"pub", "pub"}, {"tournament-snooker", "snooker"}, {"chrome-modern", "modern"}},
	Command: mbldrCommand,
})

type mpltResult struct {
	clikit.Result
	authormeshpotion.MeshPooltableReport
}

func mpltDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPooltableOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		balls       bool
		cues        bool
		rack        bool
		segments    int
		seed        int64
		woodColor   string
		feltColor   string
		brassColor  string
		cueColor    string
		pocketColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "table `style`: classic, snooker, barbox, modern, or carom")
	fs.Float64Var(&length, "length", defaults.Length, "overall table `length` in meters (0 = style default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall table `width` in meters (0 = style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall table `height` in meters (0 = style default)")
	fs.BoolVar(&balls, "balls", defaults.Balls, "include billiard, snooker, or carom balls on the baize")
	fs.BoolVar(&cues, "cues", defaults.Cues, "include resting wooden pool cues and chalk cube")
	fs.BoolVar(&rack, "rack", defaults.Rack, "include wooden triangle ball rack")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe and sphere `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for ball and cue placement variation")
	fs.StringVar(&woodColor, "wood-color", "", "table frame, rail, and leg `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&feltColor, "felt-color", "", "baize playing cloth `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&brassColor, "brass-color", "", "brass/chrome casting and hardware `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&cueColor, "cue-color", "", "wooden cue shaft and rack `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&pocketColor, "pocket-color", "", "leather drop pocket and bumper `color` in #RRGGBB hex (empty = style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pooltable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pooltable needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "classic", "snooker", "barbox", "modern", "carom":
		default:
			return clikit.Usagef("-style must be classic, snooker, barbox, modern, or carom, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshpotion.MeshPooltableOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Balls:       balls,
			Cues:        cues,
			Rack:        rack,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			FeltColor:   feltColor,
			BrassColor:  brassColor,
			CueColor:    cueColor,
			PocketColor: pocketColor,
		}

		rep, err := authormeshpotion.WriteMeshPooltableGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpltResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshpooltable"},
			MeshPooltableReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, balls=%t, cues=%t, rack=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Balls, rep.Cues, rep.Rack, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
