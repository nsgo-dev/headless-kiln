package meshcan

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcanalCommand = &clikit.Command{
	Name:    "meshcanal",
	Summary: "Generate procedural modular canal environment GLBs (venetian, amsterdam, lock, japanese, scifi)",
	Define:  mcnlDefine,
}

type mcnlResult struct {
	clikit.Result
	authorcrowd.MeshCanalReport
}

func mcnlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshCanalOptions()
	var (
		outPath      string
		preset       string
		length       float64
		channelWidth float64
		wallHeight   float64
		quayWidth    float64
		waterLevel   float64
		bridge       bool
		bollards     bool
		segments     int
		seed         int64
		wallColor    string
		quayColor    string
		waterColor   string
		trimColor    string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "canal `preset`: venetian, amsterdam, lock, japanese, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "canal segment `length` along Z in meters (> 0)")
	fs.Float64Var(&channelWidth, "channel-width", defaults.ChannelWidth, "inner water channel `width` in meters (> 0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "embankment wall `height` from bed to quay in meters (> 0)")
	fs.Float64Var(&quayWidth, "quay-width", defaults.QuayWidth, "walkway `width` on each canal bank in meters (> 0)")
	fs.Float64Var(&waterLevel, "water-level", defaults.WaterLevel, "normalized water fill `ratio` relative to wall-height (0.10..0.95)")
	fs.BoolVar(&bridge, "bridge", defaults.Bridge, "include spanning arched footbridge, lock service gantry, or overhead pipe conduits")
	fs.BoolVar(&bollards, "bollards", defaults.Bollards, "include canal-side bollards, mooring poles, railings, winches, or lanterns")
	fs.IntVar(&segments, "segments", defaults.Segments, "arch, cylinder, and water mesh `segments` (6..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stone, cobble, and wave variation")
	fs.StringVar(&wallColor, "wall-color", "", "embankment wall `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&quayColor, "quay-color", "", "quay walkway `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&waterColor, "water-color", "", "canal water or glowing coolant `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", "", "railing, bollard, bridge, or accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh canal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh canal needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "venetian", "amsterdam", "lock", "japanese", "scifi":
		default:
			return clikit.Usagef("-preset must be venetian, amsterdam, lock, japanese, or scifi, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(channelWidth) || math.IsInf(channelWidth, 0) || channelWidth <= 0 {
			return clikit.Usagef("-channel-width must be finite and > 0, got %v", channelWidth)
		}
		if math.IsNaN(wallHeight) || math.IsInf(wallHeight, 0) || wallHeight <= 0 {
			return clikit.Usagef("-wall-height must be finite and > 0, got %v", wallHeight)
		}
		if math.IsNaN(quayWidth) || math.IsInf(quayWidth, 0) || quayWidth <= 0 {
			return clikit.Usagef("-quay-width must be finite and > 0, got %v", quayWidth)
		}
		if math.IsNaN(waterLevel) || math.IsInf(waterLevel, 0) || waterLevel < 0.10 || waterLevel > 0.95 {
			return clikit.Usagef("-water-level must be in [0.10, 0.95], got %v", waterLevel)
		}
		if segments < 6 || segments > 64 {
			return clikit.Usagef("-segments must be in [6, 64], got %d", segments)
		}

		opts := authorcrowd.MeshCanalOptions{
			Preset:       preset,
			Length:       length,
			ChannelWidth: channelWidth,
			WallHeight:   wallHeight,
			QuayWidth:    quayWidth,
			WaterLevel:   waterLevel,
			Bridge:       bridge,
			Bollards:     bollards,
			Segments:     segments,
			Seed:         seed,
			WallColor:    wallColor,
			QuayColor:    quayColor,
			WaterColor:   waterColor,
			TrimColor:    trimColor,
		}

		rep, err := authorcrowd.WriteMeshCanalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcanal"},
			MeshCanalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, channel=%.2f, wall=%.2f, quay=%.2f, bridge=%t, bollards=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.ChannelWidth, rep.WallHeight, rep.QuayWidth, rep.Bridge, rep.Bollards, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
