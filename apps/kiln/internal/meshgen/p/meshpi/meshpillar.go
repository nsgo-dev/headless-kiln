package meshpi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpillarCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpillar",
	Summary: "Generate modular architectural column and pillar GLBs (doric, square, octagon, broken, scifi), and ruined pillars: a classical column, a dungeon pier and an Egyptian temple column",
	Define:  mplrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"ruined-classical", "classical"}, {"ruined-dungeon", "dungeon"}, {"ruined-egyptian", "egyptian"}},
	Command: mrplCommand,
})

type mplrResult struct {
	clikit.Result
	authormeshpotion.MeshPillarReport
}

func mplrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPillarOptions()
	var (
		outPath   string
		style     string
		height    float64
		radius    float64
		sides     int
		flutes    int
		taper     float64
		color     string
		trimColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "pillar `style`: doric, square, octagon, broken, or scifi")
	fs.Float64Var(&height, "height", defaults.Height, "total pillar `height` in meters (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "shaft base `radius` in meters (> 0)")
	fs.IntVar(&sides, "sides", defaults.Sides, "radial `segments` for circular/fluted shafts (4..64)")
	fs.IntVar(&flutes, "flutes", defaults.Flutes, "sinusoidal shaft `flutes` for doric/broken styles (0..32)")
	fs.Float64Var(&taper, "taper", defaults.Taper, "top-to-bottom shaft radius `ratio` (0.2..1.5]")
	fs.StringVar(&color, "shaft-color", defaults.Color, "shaft material `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "base, capital, and trim `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for broken pillar fracture")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pillar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pillar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "doric", "square", "octagon", "broken", "scifi":
		default:
			return clikit.Usagef("-style must be doric, square, octagon, broken, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if sides < 4 || sides > 64 {
			return clikit.Usagef("-sides must be in [4, 64], got %d", sides)
		}
		if flutes < 0 || flutes > 32 {
			return clikit.Usagef("-flutes must be in [0, 32], got %d", flutes)
		}
		if math.IsNaN(taper) || math.IsInf(taper, 0) || taper <= 0.2 || taper > 1.5 {
			return clikit.Usagef("-taper must be in (0.2, 1.5], got %v", taper)
		}

		opts := authormeshpotion.MeshPillarOptions{
			Style:     style,
			Height:    height,
			Radius:    radius,
			Sides:     sides,
			Flutes:    flutes,
			Taper:     taper,
			Color:     color,
			TrimColor: trimColor,
			Seed:      seed,
		}

		rep, err := authormeshpotion.WriteMeshPillarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshpillar"},
			MeshPillarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2f, radius=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
