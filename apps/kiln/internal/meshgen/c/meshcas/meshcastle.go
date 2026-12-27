package meshcas

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcastleCommand = &clikit.Command{
	Name:    "meshcastle",
	Summary: "Generate procedural medieval, fairytale, ruined, kasbah, and dread fortress castle GLBs",
	Define:  mcstDefine,
}

type mcstResult struct {
	clikit.Result
	authormeshcatapult.MeshCastleReport
}

func mcstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCastleOptions()
	var (
		outPath     string
		preset      string
		width       float64
		depth       float64
		wallHeight  float64
		keepHeight  float64
		towerRadius float64
		towers      int
		battlements bool
		segments    int
		seed        int64
		stoneColor  string
		roofColor   string
		trimColor   string
		gateColor   string
		bannerColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "castle `style`: medieval, fairytale, ruined, kasbah, or dread; kiln gen kit fortress makes the separate wall, tower and gate pieces")
	fs.Float64Var(&width, "width", defaults.Width, "outer curtain wall `width` along X in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "outer curtain wall `depth` along Z in meters (> 0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "curtain wall `height` in meters (> 0)")
	fs.Float64Var(&keepHeight, "keep-height", defaults.KeepHeight, "central keep `height` in meters (> 0)")
	fs.Float64Var(&towerRadius, "tower-radius", defaults.TowerRadius, "corner watchtower base `radius` in meters (> 0)")
	fs.IntVar(&towers, "towers", defaults.Towers, "number of perimeter `towers` (0..8)")
	fs.BoolVar(&battlements, "battlements", defaults.Battlements, "add crenelated battlements or spikes along parapets")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical towers, domes, and spires (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for rubble, banners, and tower variation")
	fs.StringVar(&stoneColor, "stone-color", "", "override main masonry `color` in #RRGGBB hex (empty uses style palette)")
	fs.StringVar(&roofColor, "roof-color", "", "override roof tile or spire `color` in #RRGGBB hex (empty uses style palette)")
	fs.StringVar(&trimColor, "trim-color", "", "override trim and molding `color` in #RRGGBB hex (empty uses style palette)")
	fs.StringVar(&gateColor, "gate-color", "", "override timber or iron gate `color` in #RRGGBB hex (empty uses style palette)")
	fs.StringVar(&bannerColor, "banner-color", "", "override banner or dread slit glow `color` in #RRGGBB hex (empty uses style palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh castle takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh castle needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "medieval", "fairytale", "ruined", "kasbah", "dread":
		default:
			return clikit.Usagef("-style must be medieval, fairytale, ruined, kasbah, or dread, got %q", preset)
		}

		checkPos := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return clikit.Usagef("-%s must be finite and > 0, got %v", name, v)
			}
			return nil
		}
		if err := checkPos("width", width); err != nil {
			return err
		}
		if err := checkPos("depth", depth); err != nil {
			return err
		}
		if err := checkPos("wall-height", wallHeight); err != nil {
			return err
		}
		if err := checkPos("keep-height", keepHeight); err != nil {
			return err
		}
		if err := checkPos("tower-radius", towerRadius); err != nil {
			return err
		}
		if towers < 0 || towers > 8 {
			return clikit.Usagef("-towers must be in [0, 8], got %d", towers)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshcatapult.MeshCastleOptions{
			Preset:      preset,
			Width:       width,
			Depth:       depth,
			WallHeight:  wallHeight,
			KeepHeight:  keepHeight,
			TowerRadius: towerRadius,
			Towers:      towers,
			Battlements: battlements,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			RoofColor:   roofColor,
			TrimColor:   trimColor,
			GateColor:   gateColor,
			BannerColor: bannerColor,
		}

		rep, err := authormeshcatapult.WriteMeshCastleGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcstResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcastle"},
			MeshCastleReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, width=%.1f, depth=%.1f, wall=%.1f, keep=%.1f, towers=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.WallHeight, rep.KeepHeight, rep.Towers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
