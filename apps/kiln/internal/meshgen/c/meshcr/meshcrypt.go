package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcryptCommand = &clikit.Command{
	Name:    "meshcrypt",
	Summary: "Generate procedural vaulted stone crypt, royal tomb, ossuary, pharaoh burial chamber, and barrow GLBs",
	Define:  mcrpDefine,
}

type mcrpResult struct {
	clikit.Result
	authormeshdam.MeshCryptReport
}

func mcrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCryptOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		niches      int
		sarcophagus bool
		candles     bool
		segments    int
		seed        int64
		stoneColor  string
		trimColor   string
		ironColor   string
		goldColor   string
		glowColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "crypt `style`: catacomb, royal, ossuary, pharaoh, or barrow; each is one burial chamber, and kiln gen mesh catacombs makes tunnel, stair and wall pieces")
	fs.Float64Var(&length, "length", defaults.Length, "chamber `length` along Z in meters (1.5..40)")
	fs.Float64Var(&width, "width", defaults.Width, "chamber `width` along X in meters (1.5..40)")
	fs.Float64Var(&height, "height", defaults.Height, "chamber `height` along Y in meters (1.5..40)")
	fs.IntVar(&niches, "niches", defaults.Niches, "burial wall `niches` per side (0..8)")
	fs.BoolVar(&sarcophagus, "sarcophagus", defaults.Sarcophagus, "include central sarcophagus, knight tomb, or altar centerpiece")
	fs.BoolVar(&candles, "candles", defaults.Candles, "include emissive candle clusters, soul-flame braziers, or mist orbs")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch and column radial `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for masonry and prop variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "primary stone vault and wall `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "carved marble, sandstone, and sarcophagus `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&ironColor, "iron-color", defaults.IronColor, "wrought-iron gate, brazier, and chain `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "gilded ornament, urn, and trim `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive flame, soul-fire, or mist `color` in #RRGGBB hex (default: style palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crypt takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crypt needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "catacomb", "royal", "ossuary", "pharaoh", "barrow":
		default:
			return clikit.Usagef("-style must be catacomb, royal, ossuary, pharaoh, or barrow, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.5 || length > 40 {
			return clikit.Usagef("-length must be in [1.5, 40], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.5 || width > 40 {
			return clikit.Usagef("-width must be in [1.5, 40], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.5 || height > 40 {
			return clikit.Usagef("-height must be in [1.5, 40], got %v", height)
		}
		if niches < 0 || niches > 8 {
			return clikit.Usagef("-niches must be in [0, 8], got %d", niches)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshdam.MeshCryptOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Niches:      niches,
			Sarcophagus: sarcophagus,
			Candles:     candles,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			TrimColor:   trimColor,
			IronColor:   ironColor,
			GoldColor:   goldColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshdam.WriteMeshCryptGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrpResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcrypt"},
			MeshCryptReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, niches=%d, sarcophagus=%t, candles=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Niches, rep.Sarcophagus, rep.Candles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
