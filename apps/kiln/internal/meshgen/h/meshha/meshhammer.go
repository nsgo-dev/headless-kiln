package meshha

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhammerCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshhammer",
	Summary: "Generate procedural RPG warhammer, dwarven maul, flanged mace, sledge, and sci-fi gravity hammer GLBs, and ornate medieval, dwarven, Nordic, colossal, paladin and rack-mounted warhammers",
	Define:  mhmrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"medieval", "medieval"}, {"dwarven", "dwarven"}, {"nordic", "nordic"}, {"colossal", "colossal"}, {"paladin", "paladin"}, {"stand", "stand"}},
	Command: mwhmCommand,
})

type mhmrResult struct {
	clikit.Result
	authormeshhydrant.MeshHammerReport
}

func mhmrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHammerOptions()
	var (
		outPath    string
		style      string
		length     float64
		headSize   float64
		headColor  string
		shaftColor string
		gripColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "weapon `style`: warhammer, maul, mace, sledge, or scifi; kiln gen mesh mace is the full version of mace")
	fs.Float64Var(&length, "length", 0.95, "total weapon `length` in meters (> 0; defaults to 1.35 for maul/scifi when unset)")
	fs.Float64Var(&headSize, "head-size", defaults.HeadSize, "head scale `multiplier` (0.5..2.0)")
	fs.StringVar(&headColor, "head-color", defaults.HeadColor, "head metal `color` in #RRGGBB hex")
	fs.StringVar(&shaftColor, "shaft-color", defaults.ShaftColor, "shaft material `color` in #RRGGBB hex")
	fs.StringVar(&gripColor, "grip-color", defaults.GripColor, "grip leather/wrap `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle weapon variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hammer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hammer needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "warhammer", "maul", "mace", "sledge", "scifi":
		default:
			return clikit.Usagef("-style must be warhammer, maul, mace, sledge, or scifi, got %q", style)
		}

		lengthSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "length" {
				lengthSet = true
			}
		})
		if lengthSet {
			if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
				return clikit.Usagef("-length must be finite and > 0, got %v", length)
			}
		} else {
			length = authormeshhydrant.MeshHammerDefaultLength(style)
		}

		if math.IsNaN(headSize) || math.IsInf(headSize, 0) || headSize < 0.5 || headSize > 2.0 {
			return clikit.Usagef("-head-size must be in [0.5, 2.0], got %v", headSize)
		}

		opts := authormeshhydrant.MeshHammerOptions{
			Style:      style,
			Length:     length,
			HeadSize:   headSize,
			HeadColor:  headColor,
			ShaftColor: shaftColor,
			GripColor:  gripColor,
			Seed:       seed,
		}

		rep, err := authormeshhydrant.WriteMeshHammerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhmrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshhammer"},
			MeshHammerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, headSize=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.HeadSize, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
