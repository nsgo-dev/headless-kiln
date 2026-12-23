package meshap

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshapothecaryCommand = &clikit.Command{
	Name:    "meshapothecary",
	Summary: "Generate procedural RPG apothecary shop and alchemy atelier GLBs (medieval, victorian, witch, herbalist, alchemist)",
	Define:  mapoDefine,
}

type mapoResult struct {
	clikit.Result
	authormeshbathtub.MeshApothecaryReport
}

func mapoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshApothecaryOptions()
	var (
		outPath    string
		preset     string
		width      float64
		depth      float64
		height     float64
		stories    int
		roofPitch  float64
		chimney    bool
		vials      int
		segments   int
		seed       int64
		wallColor  string
		woodColor  string
		roofColor  string
		glassColor string
		glowColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "apothecary `preset`: medieval, victorian, witch, herbalist, or alchemist")
	fs.Float64Var(&width, "width", defaults.Width, "building `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "wall/eave `height` in meters (> 0)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of `stories` (1..4)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "roof `pitch` angle in degrees (10..70)")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "include stone or brick chimney stack")
	fs.IntVar(&vials, "vials", defaults.Vials, "number of display potion `vials` (0..24)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for flasks, domes, and curved props (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for prop and framing variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "stone, plaster, or masonry wall `color` in #RRGGBB hex")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber framing, door, and herb-box `color` in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "slate, shingle, tile, or copper roof `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "display window, dome, and flask glass `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive potion, carboy, and alembic elixir `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh apothecary takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh apothecary needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "medieval", "victorian", "witch", "herbalist", "alchemist":
		default:
			return clikit.Usagef("-preset must be medieval, victorian, witch, herbalist, or alchemist, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if stories < 1 || stories > 4 {
			return clikit.Usagef("-stories must be in [1, 4], got %d", stories)
		}
		if math.IsNaN(roofPitch) || math.IsInf(roofPitch, 0) || roofPitch < 10 || roofPitch > 70 {
			return clikit.Usagef("-roof-pitch must be in [10, 70], got %v", roofPitch)
		}
		if vials < 0 || vials > 24 {
			return clikit.Usagef("-vials must be in [0, 24], got %d", vials)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshbathtub.MeshApothecaryOptions{
			Preset:     preset,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Stories:    stories,
			RoofPitch:  roofPitch,
			Chimney:    chimney,
			Vials:      vials,
			Segments:   segments,
			Seed:       seed,
			WallColor:  wallColor,
			WoodColor:  woodColor,
			RoofColor:  roofColor,
			GlassColor: glassColor,
			GlowColor:  glowColor,
		}

		rep, err := authormeshbathtub.WriteMeshApothecaryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mapoResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshapothecary"},
			MeshApothecaryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, stories=%d, vials=%d, chimney=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Stories, rep.Vials, rep.Chimney, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
