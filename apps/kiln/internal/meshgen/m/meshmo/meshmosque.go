package meshmo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmosqueCommand = &clikit.Command{
	Name:    "meshmosque",
	Summary: "Generate procedural mosque landmark GLBs (ottoman, persian, moorish, mughal, sahel)",
	Define:  mmsqDefine,
}

type mmsqResult struct {
	clikit.Result
	authormeshobservatory.MeshMosqueReport
}

func mmsqDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMosqueOptions()
	var (
		outPath       string
		preset        string
		width         float64
		depth         float64
		hallHeight    float64
		domeRadius    float64
		minarets      int
		minaretHeight float64
		segments      int
		seed          int64
		wallColor     string
		domeColor     string
		tileColor     string
		goldColor     string
		trimColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "architectural `preset`: ottoman, persian, moorish, mughal, or sahel")
	fs.Float64Var(&width, "width", defaults.Width, "prayer hall `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "prayer hall `depth` in meters (> 0)")
	fs.Float64Var(&hallHeight, "hall-height", defaults.HallHeight, "prayer hall wall `height` in meters (> 0)")
	fs.Float64Var(&domeRadius, "dome-radius", defaults.DomeRadius, "central dome `radius` in meters (> 0)")
	fs.IntVar(&minarets, "minarets", defaults.Minarets, "number of minaret `towers` (0..4)")
	fs.Float64Var(&minaretHeight, "minaret-height", defaults.MinaretHeight, "minaret tower `height` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle architectural variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall masonry/marble/adobe `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&domeColor, "dome-color", defaults.DomeColor, "dome or roof `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&tileColor, "tile-color", defaults.TileColor, "glazed tile or inlay accent `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&goldColor, "gold-color", defaults.GoldColor, "gilded brass finial and lantern `color` in #RRGGBB hex (preset default when empty)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "carved timber and arch trim `color` in #RRGGBB hex (preset default when empty)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mosque takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mosque needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "ottoman", "persian", "moorish", "mughal", "sahel":
		default:
			return clikit.Usagef("-preset must be ottoman, persian, moorish, mughal, or sahel, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(hallHeight) || math.IsInf(hallHeight, 0) || hallHeight <= 0 {
			return clikit.Usagef("-hall-height must be finite and > 0, got %v", hallHeight)
		}
		if math.IsNaN(domeRadius) || math.IsInf(domeRadius, 0) || domeRadius <= 0 {
			return clikit.Usagef("-dome-radius must be finite and > 0, got %v", domeRadius)
		}
		if minarets < 0 || minarets > 4 {
			return clikit.Usagef("-minarets must be in [0, 4], got %d", minarets)
		}
		if math.IsNaN(minaretHeight) || math.IsInf(minaretHeight, 0) || minaretHeight <= 0 {
			return clikit.Usagef("-minaret-height must be finite and > 0, got %v", minaretHeight)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshobservatory.MeshMosqueOptions{
			Preset:        preset,
			Width:         width,
			Depth:         depth,
			HallHeight:    hallHeight,
			DomeRadius:    domeRadius,
			Minarets:      minarets,
			MinaretHeight: minaretHeight,
			Segments:      segments,
			Seed:          seed,
			WallColor:     wallColor,
			DomeColor:     domeColor,
			TileColor:     tileColor,
			GoldColor:     goldColor,
			TrimColor:     trimColor,
		}

		rep, err := authormeshobservatory.WriteMeshMosqueGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmsqResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshmosque"},
			MeshMosqueReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.2f, depth=%.2f, minarets=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Minarets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
