package meshta

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtavernCommand = &clikit.Command{
	Name:    "meshtavern",
	Summary: "Generate procedural fantasy tavern, Viking mead hall, frontier saloon, pirate rum-inn, and Japanese izakaya GLBs",
	Define:  mtvnDefine,
}

type mtvnResult struct {
	clikit.Result
	authormeshtelevision.MeshTavernReport
}

func mtvnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTavernOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		stories     int
		roofPitch   float64
		chimney     bool
		sign        bool
		segments    int
		seed        int64
		wallColor   string
		timberColor string
		roofColor   string
		glassColor  string
		glowColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "tavern `preset`: medieval, nordic, saloon, pirate, or izakaya")
	fs.Float64Var(&length, "length", defaults.Length, "building `length` along X in meters (0 = preset default; 4..32)")
	fs.Float64Var(&width, "width", defaults.Width, "building `width` along Z in meters (0 = preset default; 3.5..24)")
	fs.Float64Var(&height, "height", defaults.Height, "wall `height` to eaves in meters (0 = preset default; 2.4..16)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of `stories` (0 = preset default; 1..3)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "roof slope `degrees` (0 = preset default; 15..65)")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "include stone chimney stack, smoke louver, or exhaust flue")
	fs.BoolVar(&sign, "sign", defaults.Sign, "include hanging tavern sign, saloon fascia, or noren signage")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for barrels, lanterns, and pilings (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for prop and timber variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall material `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&timberColor, "timber-color", defaults.TimberColor, "timber framing `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof shingle/tile `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "window/lantern glass `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive window/lantern glow `color` in #RRGGBB hex (empty = preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tavern takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tavern needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "medieval", "nordic", "saloon", "pirate", "izakaya":
		default:
			return clikit.Usagef("-preset must be medieval, nordic, saloon, pirate, or izakaya, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 4.0 || length > 32.0)) {
			return clikit.Usagef("-length must be 0 or in [4, 32], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 3.5 || width > 24.0)) {
			return clikit.Usagef("-width must be 0 or in [3.5, 24], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 2.4 || height > 16.0)) {
			return clikit.Usagef("-height must be 0 or in [2.4, 16], got %v", height)
		}
		if stories != 0 && (stories < 1 || stories > 3) {
			return clikit.Usagef("-stories must be 0 or in [1, 3], got %d", stories)
		}
		if math.IsNaN(roofPitch) || math.IsInf(roofPitch, 0) || (roofPitch != 0 && (roofPitch < 15.0 || roofPitch > 65.0)) {
			return clikit.Usagef("-roof-pitch must be 0 or in [15, 65], got %v", roofPitch)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshtelevision.MeshTavernOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Stories:     stories,
			RoofPitch:   roofPitch,
			Chimney:     chimney,
			Sign:        sign,
			Segments:    segments,
			Seed:        seed,
			WallColor:   wallColor,
			TimberColor: timberColor,
			RoofColor:   roofColor,
			GlassColor:  glassColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshtelevision.WriteMeshTavernGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtvnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshtavern"},
			MeshTavernReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.1fx%.1fx%.1fm, stories=%d, pitch=%.0fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Stories, rep.RoofPitch, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
