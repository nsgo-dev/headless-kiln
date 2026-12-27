package meshar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MesharchCommand = clikit.WithStyles(&clikit.Command{
	Name:    "mesharch",
	Summary: "Generate freestanding Roman, Gothic, Torii, ruin, and sci-fi archway GLBs, and monumental stone arches: a triumphal arch, a gothic gate and a natural canyon arch",
	Define:  marcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"triumphal", "roman"}, {"gothic-gate", "gothic"}, {"canyon", "canyon"}},
	Command: msarCommand,
})

type marcResult struct {
	clikit.Result
	authorcrowd.MeshArchReport
}

func marcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshArchOptions()
	var (
		outPath   string
		style     string
		span      float64
		height    float64
		depth     float64
		segments  int
		color     string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "archway `style`: roman, gothic, torii, ruin, or scifi; kiln gen mesh torii is the full version of torii")
	fs.Float64Var(&span, "span", defaults.Span, "clear inner opening `span` between piers in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "total archway `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "front-to-back archway `depth` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve `segments` along the arch ring (4..48)")
	fs.StringVar(&color, "body-color", "", "optional body `color` override in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "optional trim/keystone/glow `color` override in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` (used by ruin style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh arch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh arch needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "roman", "gothic", "torii", "ruin", "scifi":
		default:
			return clikit.Usagef("-style must be roman, gothic, torii, ruin, or scifi, got %q", style)
		}

		if math.IsNaN(span) || math.IsInf(span, 0) || span <= 0 {
			return clikit.Usagef("-span must be finite and > 0, got %v", span)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if segments < 4 || segments > 48 {
			return clikit.Usagef("-segments must be in [4, 48], got %d", segments)
		}

		opts := authorcrowd.MeshArchOptions{
			Style:     style,
			Span:      span,
			Height:    height,
			Depth:     depth,
			Segments:  segments,
			Color:     color,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := authorcrowd.WriteMeshArchGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := marcResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "mesharch"},
			MeshArchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, span=%g, height=%g, depth=%g, segments=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Span, rep.Height, rep.Depth, rep.Segments, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
