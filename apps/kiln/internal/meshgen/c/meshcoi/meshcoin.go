package meshcoi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcoinCommand = &clikit.Command{
	Name:    "meshcoin",
	Summary: "Generate procedural gold coin pickup, stack, treasure pile, ancient coin, and sci-fi credit chip GLBs",
	Define:  mcinDefine,
}

type mcinResult struct {
	clikit.Result
	authormeshdam.MeshCoinReport
}

func mcinDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCoinOptions()
	var (
		outPath     string
		style       string
		radius      float64
		count       int
		glow        bool
		metalColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "coin `style`: pickup, stack, pile, ancient, or credchip; kiln gen mesh treasurepile is the full version of pile")
	fs.Float64Var(&radius, "radius", defaults.Radius, "single coin `radius` in meters (0 uses style default: 0.12 pickup/ancient/credchip, 0.03 stack/pile)")
	fs.IntVar(&count, "count", defaults.Count, "coin `count` for stack or pile (1..40)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "add subtle emissive glow on emblem or denomination strip")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "primary metal material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emblem or strip material `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for stack jitter and pile scatter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh coin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh coin needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "pickup", "stack", "pile", "ancient", "credchip":
		default:
			return clikit.Usagef("-style must be pickup, stack, pile, ancient, or credchip, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if count < 1 || count > 40 {
			return clikit.Usagef("-count must be in [1, 40], got %d", count)
		}

		opts := authormeshdam.MeshCoinOptions{
			Style:       style,
			Radius:      radius,
			Count:       count,
			Glow:        glow,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshdam.WriteMeshCoinGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcinResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshcoin"},
			MeshCoinReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.3f, count=%d, glow=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Count, rep.Glow, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
