package meshsi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsignCommand = &clikit.Command{
	Name:    "meshsign",
	Summary: "Generate grounded game signage props (waypost, tavern, noticeboard, roadsign, billboard) with [0, 1] panel UVs",
	Define:  msgnDefine,
}

type msgnResult struct {
	clikit.Result
	authormeshsplit.MeshSignReport
}

func msgnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSignOptions()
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
			return clikit.Usagef("gen mesh sign takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sign needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "waypost", "tavern", "noticeboard", "roadsign", "billboard":
		default:
			return clikit.Usagef("-style must be waypost, tavern, noticeboard, roadsign, or billboard, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if boards < 1 || boards > 6 {
			return clikit.Usagef("-boards must be in [1, 6], got %d", boards)
		}

		opts := authormeshsplit.MeshSignOptions{
			Style:      style,
			Height:     height,
			Boards:     boards,
			PostColor:  postColor,
			PanelColor: panelColor,
			Seed:       seed,
		}

		rep, err := authormeshsplit.WriteMeshSignGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msgnResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshsign"},
			MeshSignReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, boards=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Boards, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
