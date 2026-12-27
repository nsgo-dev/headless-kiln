package meshto

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/l/meshla"
)

var MeshtorchCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshtorch",
	Summary: "Generate procedural dungeon wall sconce, handheld wood, iron cage brazier, tiki, and arcane crystal torches with optional emissive flame and wall bracket, and detailed dungeon, gothic and dwarven wall torches, and a plain wall torch in a fire basket",
	Define:  mtrcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"dungeon", "dungeon"}, {"gothic", "gothic"}, {"dwarven", "dwarven"}},
	Command: mtrcwCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"basket-sconce", "torch"}},
	Command: meshla.LampCommand,
})

type mtrcResult struct {
	clikit.Result
	authormeshbook.MeshTorchReport
}

func mtrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshTorchOptions()
	var (
		style      string
		length     float64
		lit        bool
		bracket    bool
		woodColor  string
		metalColor string
		flameColor string
		seed       int64
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&style, "style", defaults.Style, "torch `style`: sconce, handheld, cage, tiki, or arcane; kiln gen mesh tiki makes a tiki torch on a stand")
	fs.Float64Var(&length, "length", defaults.Length, "torch shaft `length` in metres (0 uses style default: 0.65m, or 1.5m for tiki)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "generate sculpted emissive flame or glowing crystal submesh")
	fs.BoolVar(&bracket, "bracket", defaults.Bracket, "add wrought-iron wall mounting plate and ring holder (defaults true for sconce and cage, false for others unless set)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "wood shaft sRGB `#RRGGBB` base color")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "iron/metal fittings sRGB `#RRGGBB` base color")
	fs.StringVar(&flameColor, "flame-color", defaults.FlameColor, "emissive flame/crystal sRGB `#RRGGBB` base color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic flame and wood variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh torch takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh torch needs -o <output.glb>")
		}

		bracketExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "bracket" {
				bracketExplicit = true
			}
		})
		resolvedBracket := bracket
		if !bracketExplicit {
			s := strings.ToLower(strings.TrimSpace(style))
			if s == "" {
				s = defaults.Style
			}
			resolvedBracket = s == "sconce" || s == "cage"
		}

		opts := authormeshbook.MeshTorchOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			Bracket:    resolvedBracket,
			WoodColor:  woodColor,
			MetalColor: metalColor,
			FlameColor: flameColor,
			Seed:       seed,
		}

		rep, err := authormeshbook.WriteMeshTorchGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh torch:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mtrcResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtorch"},
			MeshTorchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.3gm, lit=%t, bracket=%t, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Bracket,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
