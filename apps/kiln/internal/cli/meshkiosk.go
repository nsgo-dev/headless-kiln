package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshkioskCommand = &command{
	name:    "meshkiosk",
	summary: "Generate procedural street-vendor kiosks and food stalls (yatai, newsstand, ticket, foodcart, cyberpunk) with awnings, glowing signs/lanterns, and optional customer stools",
	define:  mkskDefine,
}

type mkskResult struct {
	result
	author.MeshKioskReport
}

func mkskDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshKioskOptions()
	var (
		style       string
		width       float64
		depth       float64
		height      float64
		lit         bool
		stools      bool
		bodyColor   string
		awningColor string
		glowColor   string
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&style, "style", defaults.Style, "kiosk `style`: yatai, newsstand, ticket, foodcart, or cyberpunk")
	fs.Float64Var(&width, "width", defaults.Width, "kiosk `width` in metres (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "kiosk `depth` in metres (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "kiosk `height` in metres (0 uses style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate paper lanterns, interior bulb, backlit ads, or neon marquee signs")
	fs.BoolVar(&stools, "stools", defaults.Stools, "add front customer stools along the counter (defaults true for yatai and cyberpunk, false for others unless set)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "booth body sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&awningColor, "awning-color", defaults.AwningColor, "awning, noren, umbrella, or shutter sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive lantern, marquee, or neon sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshkiosk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshkiosk needs -o <output.glb>")
		}

		stoolsExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "stools" {
				stoolsExplicit = true
			}
		})
		resolvedStools := stools
		if !stoolsExplicit {
			s := strings.ToLower(strings.TrimSpace(style))
			if s == "" {
				s = defaults.Style
			}
			resolvedStools = s == "yatai" || s == "cyberpunk"
		}

		opts := author.MeshKioskOptions{
			Style:       style,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Lit:         lit,
			Stools:      resolvedStools,
			BodyColor:   bodyColor,
			AwningColor: awningColor,
			GlowColor:   glowColor,
		}

		rep, err := author.WriteMeshKioskGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "meshkiosk:") {
				return usagef("%v", err)
			}
			return err
		}

		doc := mkskResult{
			result:          result{Version: jsonVersion, Command: "meshkiosk"},
			MeshKioskReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, stools=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Stools,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
