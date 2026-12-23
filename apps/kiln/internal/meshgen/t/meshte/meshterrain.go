package meshte

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshterrainCommand = &clikit.Command{
	Name:    "meshterrain",
	Summary: "Generate seeded procedural 3D terrain chunk GLBs",
	Define:  mterDefine,
}

type mterResult struct {
	clikit.Result
	authormeshuvcopy.MeshTerrainReport
}

func mterDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTerrainOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		height      float64
		segs        int
		freq        float64
		octaves     int
		seed        int64
		biomeColors bool
		skirt       float64
		uvTile      float64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "terrain `preset`: hills, mountains, canyon, island, crater, or dunes")
	fs.Float64Var(&width, "width", defaults.Width, "chunk `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "chunk `depth` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "maximum vertical `relief` in meters (> 0)")
	fs.IntVar(&segs, "segments", defaults.Segs, "grid resolution `N` producing N x N quads (4..256)")
	fs.Float64Var(&freq, "frequency", defaults.Frequency, "base procedural noise `frequency` (> 0)")
	fs.IntVar(&octaves, "octaves", defaults.Octaves, "noise `octaves` (1..8)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic heightfield `seed`")
	fs.BoolVar(&biomeColors, "biome-colors", defaults.BiomeColors, "bake elevation and slope biome shading into COLOR_0")
	fs.Float64Var(&skirt, "skirt", defaults.SkirtDepth, "downward perimeter chunk skirt `depth` in meters (>= 0)")
	fs.Float64Var(&uvTile, "uv-tile", defaults.UVTile, "world-space UV `tiling` factor (> 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh terrain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh terrain needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "hills", "mountains", "canyon", "island", "crater", "dunes":
		default:
			return clikit.Usagef("-preset must be hills, mountains, canyon, island, crater, or dunes, got %q", preset)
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
		if segs < 4 || segs > 256 {
			return clikit.Usagef("-segments must be in [4, 256], got %d", segs)
		}
		if math.IsNaN(freq) || math.IsInf(freq, 0) || freq <= 0 {
			return clikit.Usagef("-frequency must be finite and > 0, got %v", freq)
		}
		if octaves < 1 || octaves > 8 {
			return clikit.Usagef("-octaves must be in [1, 8], got %d", octaves)
		}
		if math.IsNaN(skirt) || math.IsInf(skirt, 0) || skirt < 0 {
			return clikit.Usagef("-skirt must be finite and >= 0, got %v", skirt)
		}
		if math.IsNaN(uvTile) || math.IsInf(uvTile, 0) || uvTile <= 0 {
			return clikit.Usagef("-uv-tile must be finite and > 0, got %v", uvTile)
		}

		opts := authormeshuvcopy.MeshTerrainOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Segs:        segs,
			Frequency:   freq,
			Octaves:     octaves,
			Seed:        seed,
			BiomeColors: biomeColors,
			SkirtDepth:  skirt,
			UVTile:      uvTile,
		}

		rep, err := authormeshuvcopy.WriteMeshTerrainGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mterResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshterrain"},
			MeshTerrainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, segs=%d, verts=%d, tris=%d, y=[%.2f, %.2f])\n",
				rep.Output, rep.Preset, rep.Segs, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
