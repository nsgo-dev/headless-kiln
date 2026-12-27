package meshv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshvendingCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshvending",
	Summary: "Generate procedural urban/cyberpunk vending machine and kiosk GLBs (drink, snack, retro, kiosk, scifi), and detailed Japanese, American and cyber drink and soda machines",
	Define:  mvndDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"japanese", "japanese"}, {"american", "american"}, {"cyber", "cyber"}},
	Command: mvnddCommand,
})

type mvndResult struct {
	clikit.Result
	authormeshweld.MeshVendingReport
}

func mvndDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshVendingOptions()
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		lit       bool
		stocked   bool
		bodyColor string
		trimColor string
		glowColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "machine `style`: drink, snack, retro, kiosk, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "cabinet `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "cabinet `height` in meters (> 0)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate emissive display showcase, screen, and marquee")
	fs.BoolVar(&stocked, "stocked", defaults.Stocked, "populate interior shelves with miniature cans or snack boxes")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted cabinet body `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "metallic trim, bezel, and chute `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive display and marquee `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for shelf item variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh vending takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh vending needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "drink", "snack", "retro", "kiosk", "scifi":
		default:
			return clikit.Usagef("-style must be drink, snack, retro, kiosk, or scifi, got %q", style)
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

		opts := authormeshweld.MeshVendingOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			Lit:       lit,
			Stocked:   stocked,
			BodyColor: bodyColor,
			TrimColor: trimColor,
			GlowColor: glowColor,
			Seed:      seed,
		}

		rep, err := authormeshweld.WriteMeshVendingGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvndResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshvending"},
			MeshVendingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2f, lit=%t, stocked=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Stocked, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
