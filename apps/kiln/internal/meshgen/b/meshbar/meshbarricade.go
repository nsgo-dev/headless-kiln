package meshbar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbarricadeCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbarricade",
	Summary: "Generate tactical cover and defensive barricade GLBs (sandbag, jersey, spikes, sawhorse, scifi), and barricade walls: a concrete T-wall, a sandbag post and a row of riot shields",
	Define:  mbrcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"t-wall", "concrete"}, {"sandbag-post", "sandbag"}, {"riot-shield", "scifi"}},
	Command: mbrcwCommand,
})

type mbrcResult struct {
	clikit.Result
	authormeshbathtub.MeshBarricadeReport
}

func mbrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBarricadeOptions()
	var (
		outPath     string
		style       string
		length      float64
		height      float64
		curve       float64
		bodyColor   string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "barricade `style`: sandbag, jersey, spikes, sawhorse, or scifi; kiln gen mesh roadbarrier is the full version of sawhorse and kiln gen mesh spikewall of spikes")
	fs.Float64Var(&length, "length", defaults.Length, "barricade `length` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "cover `height` in meters (> 0)")
	fs.Float64Var(&curve, "curve", defaults.Curve, "arc curvature `angle` in degrees (0..90)")
	fs.StringVar(&bodyColor, "body-color", "", "primary material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "accent material `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic bag/stake jitter")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh barricade takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh barricade needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "sandbag", "jersey", "spikes", "sawhorse", "scifi":
		default:
			return clikit.Usagef("-style must be sandbag, jersey, spikes, sawhorse, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(curve) || math.IsInf(curve, 0) || curve < 0 || curve > 90 {
			return clikit.Usagef("-curve must be in [0, 90], got %v", curve)
		}

		opts := authormeshbathtub.MeshBarricadeOptions{
			Style:       style,
			Length:      length,
			Height:      height,
			Curve:       curve,
			BodyColor:   bodyColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshbathtub.WriteMeshBarricadeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrcResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshbarricade"},
			MeshBarricadeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, height=%.2fm, curve=%.1fdeg, parts=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Height, rep.Curve, rep.Parts, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
