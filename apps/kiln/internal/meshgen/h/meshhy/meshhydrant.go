package meshhy

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhydrantCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshhydrant",
	Summary: "Generate procedural urban fire hydrant, standpipe, and bollard GLBs (american, european, industrial, bollard, vintage, and three with cap chains and two-tone paint)",
	Define:  mhydDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"chained-american", "american"}, {"chained-european", "european"}, {"chained-industrial", "industrial"}},
	Command: mfrhdCommand,
})

type mhydResult struct {
	clikit.Result
	authormeshhydrant.MeshHydrantReport
}

func mhydDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHydrantOptions()
	var (
		outPath   string
		style     string
		height    float64
		segments  int
		bolts     bool
		bodyColor string
		capColor  string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "hydrant `style`: american, european, industrial, bollard, or vintage; kiln gen mesh bollard is the full version of bollard")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.BoolVar(&bolts, "bolts", defaults.Bolts, "add hex bolt heads around base and bonnet flanges")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted cast-iron body `color` in #RRGGBB hex")
	fs.StringVar(&capColor, "cap-color", defaults.CapColor, "metallic nozzle cap, bolt, and hardware `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hydrant takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hydrant needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "american", "european", "industrial", "bollard", "vintage":
		default:
			return clikit.Usagef("-style must be american, european, industrial, bollard, or vintage, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshHydrantOptions{
			Style:     style,
			Height:    height,
			Segments:  segments,
			Bolts:     bolts,
			BodyColor: bodyColor,
			CapColor:  capColor,
			Seed:      seed,
		}

		rep, err := authormeshhydrant.WriteMeshHydrantGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhydResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshhydrant"},
			MeshHydrantReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2f, segments=%d, bolts=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Segments, rep.Bolts, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
