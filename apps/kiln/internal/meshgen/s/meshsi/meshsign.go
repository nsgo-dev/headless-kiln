package meshsi

import (
	"cmp"
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// MeshsignTypes are the types of kiln gen mesh sign that MeshsignCommand builds. The blank signs are the engine's roadsign, tavern and noticeboard, next to the road-sign, tavern-sign and notice-board of cmdsi.SignCommand, which carry text.
var MeshsignTypes = []string{"waypost", "billboard", "blank-road-sign", "blank-tavern-sign", "blank-notice-board"}

// msgnStyles are the engine's names of the types that have another.
var msgnStyles = map[string]string{"blank-road-sign": "roadsign", "blank-tavern-sign": "tavern", "blank-notice-board": "noticeboard"}

// MeshsignCommand is the builder of MeshsignTypes: signs whose blank panels have [0, 1] UVs for a texture of one's own.
var MeshsignCommand = &clikit.Command{
	Name:    "meshsign",
	Summary: "Generate signs with blank panels to texture (waypost, billboard, road, tavern and notice-board signs)",
	Define:  msgnDefine,
}

type msgnResult struct {
	clikit.Result
	Type string `json:"type"`
	File string `json:"file"`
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
	fs.StringVar(&style, "type", MeshsignTypes[0], "sign `type`: "+strings.Join(MeshsignTypes, ", "))
	fs.Float64Var(&height, "height", defaults.Height, "total sign `height` in meters (0 uses style default: 2.4 waypost/tavern/roadsign, 2.2 noticeboard, 4.5 billboard)")
	fs.IntVar(&boards, "boards", defaults.Boards, "number of directional arrow `boards` for waypost (1..6)")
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
		if !slices.Contains(MeshsignTypes, style) {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(MeshsignTypes, ", "), style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if boards < 1 || boards > 6 {
			return clikit.Usagef("-boards must be in [1, 6], got %d", boards)
		}

		opts := authormeshsplit.MeshSignOptions{
			Style:      cmp.Or(msgnStyles[style], style),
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

		rep.Style = style
		doc := msgnResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshsign"},
			Type:           style,
			File:           rep.Output,
			MeshSignReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, height=%.2fm, boards=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Boards, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
