package meshde

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdeskCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshdesk",
	Summary: "Generate procedural executive, scholar, school, computer, and sci-fi console desk GLBs, and office desks: executive, standing with two monitors and noir detective",
	Define:  mdskDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"executive-office", "executive"}, {"standing", "standing"}, {"detective", "detective"}},
	Command: mdskoCommand,
})

type mdskResult struct {
	clikit.Result
	authormeshfiretruck.MeshDeskReport
}

func mdskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDeskOptions()
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		drawers     bool
		monitors    bool
		bodyColor   string
		trimColor   string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "desk `style`: executive, scholar, school, computer, or console; kiln gen mesh console is the full version of console")
	fs.Float64Var(&width, "width", defaults.Width, "overall desk `width` in meters (0.6..4.0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall desk `depth` in meters (0.4..2.0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall desktop `height` in meters (0.45..1.3)")
	fs.BoolVar(&drawers, "drawers", true, "include side drawer pedestals or under-desk drawers with metallic pulls")
	fs.BoolVar(&monitors, "monitors", false, "include glowing display screens (defaults to true for computer and console unless set)")
	fs.StringVar(&bodyColor, "body-color", "", "desk body wood/alloy `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "frame/leg/pull metallic `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "leather blotter, tray, or emissive screen `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh desk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh desk needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "executive", "scholar", "school", "computer", "console":
		default:
			return clikit.Usagef("-style must be executive, scholar, school, computer, or console, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.6 || width > 4.0 {
			return clikit.Usagef("-width must be in [0.6, 4.0], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.4 || depth > 2.0 {
			return clikit.Usagef("-depth must be in [0.4, 2.0], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.45 || height > 1.3 {
			return clikit.Usagef("-height must be in [0.45, 1.3], got %v", height)
		}

		var drawersSet, monitorsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "drawers":
				drawersSet = true
			case "monitors":
				monitorsSet = true
			}
		})

		opts := authormeshfiretruck.MeshDeskOptions{
			Style:       style,
			Width:       width,
			Depth:       depth,
			Height:      height,
			BodyColor:   bodyColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
			Seed:        seed,
		}
		if drawersSet {
			d := drawers
			opts.Drawers = &d
		}
		if monitorsSet {
			m := monitors
			opts.Monitors = &m
		}

		rep, err := authormeshfiretruck.WriteMeshDeskGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdskResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshdesk"},
			MeshDeskReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2fx%.2fm, drawers=%t, monitors=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Drawers, rep.Monitors, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
