package meshbu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbusstopCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbusstop",
	Summary: "Generate grounded bus stop shelter and transit signpost GLBs (modern, rural, retro, cyberpunk, signpost, arched modern, timber rural, cyber)",
	Define:  mbstDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"arched-modern", "modern"}, {"timber-rural", "rural"}, {"cyber", "cyber"}},
	Command: mbsspCommand,
})

type mbstResult struct {
	clikit.Result
	authorcrowd.MeshBusstopReport
}

func mbstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshBusstopOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		bench      bool
		lit        bool
		frameColor string
		roofColor  string
		glowColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bus stop `style`: modern, rural, retro, cyberpunk, or signpost")
	fs.Float64Var(&width, "width", defaults.Width, "shelter `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "shelter `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "shelter `height` in meters (> 0)")
	fs.BoolVar(&bench, "bench", defaults.Bench, "include integrated waiting bench")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate ad-lightbox, roof light strip, and timetable display")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame/structure base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof/canopy base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive display/light `color` in #RRGGBB hex (default depends on style)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh busstop takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh busstop needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "modern", "rural", "retro", "cyberpunk", "signpost":
		default:
			return clikit.Usagef("-style must be modern, rural, retro, cyberpunk, or signpost, got %q", style)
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

		opts := authorcrowd.MeshBusstopOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Bench:      bench,
			Lit:        lit,
			FrameColor: frameColor,
			RoofColor:  roofColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}
		rep, err := authorcrowd.WriteMeshBusstopGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbstResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshbusstop"},
			MeshBusstopReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, bench=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Bench, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
