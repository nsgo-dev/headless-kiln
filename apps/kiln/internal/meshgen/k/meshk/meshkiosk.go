package meshk

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshkioskCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshkiosk",
	Summary: "Generate procedural street-vendor kiosks and food stalls (yatai, newsstand, ticket, foodcart, cyberpunk) with awnings, glowing signs/lanterns, and optional customer stools, and detailed street vendor carts: a ramen yatai, a neon noodle bar and a crepe cart",
	Define:  mkskDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"ramen-yatai", "yatai"}, {"noodle-bar", "cyberpunk"}, {"crepe", "crepe"}},
	Command: mstvCommand,
})

type mkskResult struct {
	clikit.Result
	authormeshbook.MeshKioskReport
}

func mkskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshKioskOptions()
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

	fs.StringVar(&style, "style", defaults.Style, "kiosk `style`: yatai, newsstand, ticket, foodcart, or cyberpunk; kiln gen mesh newsstand is the full version of newsstand; kiln gen mesh hotdogcart is the full version of foodcart; kiln gen mesh ticketbooth is the full version of ticket")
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
			return clikit.Usagef("gen mesh kiosk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh kiosk needs -o <output.glb>")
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

		opts := authormeshbook.MeshKioskOptions{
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

		rep, err := authormeshbook.WriteMeshKioskGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh kiosk:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mkskResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshkiosk"},
			MeshKioskReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, lit=%t, stools=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Stools,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
