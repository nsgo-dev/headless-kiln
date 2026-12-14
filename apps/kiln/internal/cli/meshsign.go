package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshsignCommand = &command{
	name:    "meshsign",
	summary: "Generate grounded game signage props (waypost, tavern, noticeboard, roadsign, billboard) with [0, 1] panel UVs",
	define:  msgnDefine,
}

type msgnResult struct {
	result
	author.MeshSignReport
}

func msgnDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSignOptions()
	var (
		outPath    string
		style      string
		height     float64
		boards     int
		postColor  string
		panelColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "sign `style`: waypost, tavern, noticeboard, roadsign, or billboard")
	fs.Float64Var(&height, "height", defaults.Height, "total sign `height` in meters (0 uses style default: 2.4 waypost/tavern/roadsign, 2.2 noticeboard, 4.5 billboard)")
	fs.IntVar(&boards, "boards", defaults.Boards, "number of directional arrow `boards` for waypost style (1..6)")
	fs.StringVar(&postColor, "post-color", defaults.PostColor, "post/frame base `color` in #RRGGBB hex")
	fs.StringVar(&panelColor, "panel-color", defaults.PanelColor, "sign panel base `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for board angle and roadsign shape variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshsign takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshsign needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "waypost", "tavern", "noticeboard", "roadsign", "billboard":
		default:
			return usagef("-style must be waypost, tavern, noticeboard, roadsign, or billboard, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if boards < 1 || boards > 6 {
			return usagef("-boards must be in [1, 6], got %d", boards)
		}

		opts := author.MeshSignOptions{
			Style:      style,
			Height:     height,
			Boards:     boards,
			PostColor:  postColor,
			PanelColor: panelColor,
			Seed:       seed,
		}

		rep, err := author.WriteMeshSignGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msgnResult{
			result:         result{Version: jsonVersion, Command: "meshsign"},
			MeshSignReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2fm, boards=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Boards, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
