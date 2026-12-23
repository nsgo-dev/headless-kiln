package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpolicestationCommand = &clikit.Command{
	Name:    "meshpolicestation",
	Summary: "Generate procedural police precinct, modern HQ, Japanese koban, county sheriff, and cyberpunk precinct bunker GLBs",
	Define:  mpolDefine,
}

type mpolResult struct {
	clikit.Result
	authormeshpotion.MeshPolicestationReport
}

func mpolDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPolicestationOptions()
	var (
		outPath       string
		preset        string
		width         float64
		depth         float64
		height        float64
		stories       int
		antennaHeight float64
		bollards      int
		segments      int
		seed          int64
		wallColor     string
		trimColor     string
		glassColor    string
		blueColor     string
		lightColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "police station `preset`: precinct, modern, koban, sheriff, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "building footprint `width` in meters (0 uses preset default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building footprint `depth` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "main building roof `height` in meters (0 uses preset default)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of building `stories` (0 uses preset default, 1..12)")
	fs.Float64Var(&antennaHeight, "antenna-height", defaults.AntennaHeight, "rooftop radio tower or mast `height` in meters (0 uses preset default)")
	fs.IntVar(&bollards, "bollards", defaults.Bollards, "number of front security `bollards` (0..24)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for globes, arches, bollards, and masts (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed` for lit windows, rooftop units, and hardware")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "primary masonry, concrete, or armor wall `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "limestone, timber, or architectural trim `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted office and booth window glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&blueColor, "blue-color", defaults.BlueColor, "iconic glowing blue police globe and signage `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "secondary beacon, red koban globe, or warm window glow `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh policestation takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh policestation needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "precinct", "modern", "koban", "sheriff", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be precinct, modern, koban, sheriff, or cyberpunk, got %q", preset)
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
		if stories < 0 || stories > 12 {
			return clikit.Usagef("-stories must be in [0, 12], got %d", stories)
		}
		if math.IsNaN(antennaHeight) || math.IsInf(antennaHeight, 0) || antennaHeight < 0 {
			return clikit.Usagef("-antenna-height must be finite and >= 0, got %v", antennaHeight)
		}
		if bollards < 0 || bollards > 24 {
			return clikit.Usagef("-bollards must be in [0, 24], got %d", bollards)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshpotion.MeshPolicestationOptions{
			Preset:        preset,
			Width:         width,
			Depth:         depth,
			Height:        height,
			Stories:       stories,
			AntennaHeight: antennaHeight,
			Bollards:      bollards,
			Segments:      segments,
			Seed:          seed,
			WallColor:     wallColor,
			TrimColor:     trimColor,
			GlassColor:    glassColor,
			BlueColor:     blueColor,
			LightColor:    lightColor,
		}

		rep, err := authormeshpotion.WriteMeshPolicestationGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpolResult{
			Result:                  clikit.Result{Version: clikit.JSONVersion, Command: "meshpolicestation"},
			MeshPolicestationReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, stories=%d, antenna=%.2fm, bollards=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Stories,
				rep.AntennaHeight, rep.Bollards, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
