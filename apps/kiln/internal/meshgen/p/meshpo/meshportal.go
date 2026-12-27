package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshportalCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshportal",
	Summary: "Generate procedural stargate, arcane, obsidian, sci-fi, and telepad portal GLBs, portal rings (jumpgate, astrolabe, crystal) and fantasy portal gates (arcane, demonic, waygate)",
	Define:  mprtDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"jumpgate", "jumpgate"}, {"astrolabe", "astrolabe"}, {"crystal", "crystal"}},
	Command: mprgCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"arcane-gate", "arcane"}, {"demonic", "demonic"}, {"waygate", "waygate"}},
	Command: mpgtCommand,
})

type mprtResult struct {
	clikit.Result
	authormeshpotion.MeshPortalReport
}

func mprtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPortalOptions()
	var (
		outPath     string
		style       string
		radius      float64
		active      bool
		steps       bool
		chevrons    int
		frameColor  string
		vortexColor string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "portal `style`: stargate, arcane, obsidian, scifi, or telepad; kiln gen mesh teleporter is the full version of telepad")
	fs.Float64Var(&radius, "radius", defaults.Radius, "portal opening `radius` in meters (> 0)")
	fs.BoolVar(&active, "active", defaults.Active, "generate glowing double-sided portal energy vortex submesh")
	fs.BoolVar(&steps, "steps", defaults.Steps, "add stepped entrance dais or ramp at the base")
	fs.IntVar(&chevrons, "chevrons", defaults.Chevrons, "radial chevron or rune block `count` (4..12)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&vortexColor, "vortex-color", defaults.VortexColor, "vortex energy `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent trim and rune `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh portal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh portal needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "stargate", "arcane", "obsidian", "scifi", "telepad":
		default:
			return clikit.Usagef("-style must be stargate, arcane, obsidian, scifi, or telepad, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if chevrons < 4 || chevrons > 12 {
			return clikit.Usagef("-chevrons must be in [4, 12], got %d", chevrons)
		}

		opts := authormeshpotion.MeshPortalOptions{
			Style:       style,
			Radius:      radius,
			Active:      active,
			Steps:       steps,
			Chevrons:    chevrons,
			FrameColor:  frameColor,
			VortexColor: vortexColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshpotion.WriteMeshPortalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshportal"},
			MeshPortalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%g, active=%t, steps=%t, chevrons=%d, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Active, rep.Steps, rep.Chevrons, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
