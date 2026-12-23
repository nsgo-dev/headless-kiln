package meshha

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshharpCommand = &clikit.Command{
	Name:    "meshharp",
	Summary: "Generate procedural harp and lyre GLBs (concert, celtic, lyre, elven, laser)",
	Define:  mhrpDefine,
}

type mhrpResult struct {
	clikit.Result
	authormeshhydrant.MeshHarpReport
}

func mhrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHarpOptions()
	var (
		outPath         string
		preset          string
		height          float64
		width           float64
		depth           float64
		stringsCount    int
		pedals          int
		segments        int
		seed            int64
		woodColor       string
		goldColor       string
		stringColor     string
		soundboardColor string
		glowColor       string
		asJSON          bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "harp `preset`: concert, celtic, lyre, elven, or laser")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (0 = preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall prop `width` in meters (0 = preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall prop `depth` in meters (0 = preset default)")
	fs.IntVar(&stringsCount, "strings", defaults.Strings, "number of `strings` (0 = preset default; 4..64)")
	fs.IntVar(&pedals, "pedals", defaults.Pedals, "number of foot `pedals` (-1 = preset default: 7 for concert, 0 for others; 0..9)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve `segments` (6..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "frame/wood material `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "gilded/trim material `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&stringColor, "string-color", defaults.StringColor, "string material `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&soundboardColor, "soundboard-color", defaults.SoundboardColor, "soundboard material `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive glow `color` in #RRGGBB hex (empty = preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh harp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh harp needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "concert", "celtic", "lyre", "elven", "laser":
		default:
			return clikit.Usagef("-preset must be concert, celtic, lyre, elven, or laser, got %q", preset)
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (setFlags["height"] && height == 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 || (setFlags["width"] && width == 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 || (setFlags["depth"] && depth == 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if stringsCount != 0 && (stringsCount < 4 || stringsCount > 64) {
			return clikit.Usagef("-strings must be 0 or in [4, 64], got %d", stringsCount)
		}
		if pedals < -1 || pedals > 9 {
			return clikit.Usagef("-pedals must be in [-1, 9], got %d", pedals)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshHarpOptions{
			Preset:          preset,
			Height:          height,
			Width:           width,
			Depth:           depth,
			Strings:         stringsCount,
			Pedals:          pedals,
			Segments:        segments,
			Seed:            seed,
			WoodColor:       woodColor,
			GoldColor:       goldColor,
			StringColor:     stringColor,
			SoundboardColor: soundboardColor,
			GlowColor:       glowColor,
		}

		rep, err := authormeshhydrant.WriteMeshHarpGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhrpResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshharp"},
			MeshHarpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, height=%.2f, strings=%d, pedals=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.Strings, rep.Pedals, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
