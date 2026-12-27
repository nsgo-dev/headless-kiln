package meshbe

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbeehiveCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbeehive",
	Summary: "Generate procedural Langstroth, woven skep, wild, hollow-log, garden bee hotel, tiered Langstroth, sheltered skep, and top-bar beehive GLBs, and beekeeping sets: an apiary of two Langstroth hives, skeps under a roof and a honey harvest table",
	Define:  mbhvDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"tiered-langstroth", "langstroth"}, {"sheltered-skep", "skep"}, {"topbar", "topbar"}},
	Command: mbhbCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"apiary", "apiary"}, {"skep-shelter", "skep"}, {"harvest", "harvest"}},
	Command: mbkpgCommand,
})

type mbhvResult struct {
	clikit.Result
	authorseamrepair.MeshBeehiveReport
}

func mbhvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBeehiveOptions()
	var (
		outPath    string
		style      string
		boxes      int
		honey      bool
		bodyColor  string
		roofColor  string
		honeyColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "beehive `style`: langstroth, skep, wild, log, or hotel")
	fs.IntVar(&boxes, "boxes", defaults.Boxes, "number of stacked hive super `boxes` on langstroth (1..4)")
	fs.BoolVar(&honey, "honey", true, "include glossy golden dripping honey accents around entrance and base")
	fs.StringVar(&bodyColor, "body-color", "", "hive body base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof, lid, stand, or branch base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&honeyColor, "honey-color", "", "dripping honey accent `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beehive takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beehive needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "langstroth", "skep", "wild", "log", "hotel":
		default:
			return clikit.Usagef("-style must be langstroth, skep, wild, log, or hotel, got %q", style)
		}

		if boxes < 1 || boxes > 4 {
			return clikit.Usagef("-boxes must be in [1, 4], got %d", boxes)
		}

		hVal := honey
		opts := authorseamrepair.MeshBeehiveOptions{
			Style:      style,
			Boxes:      boxes,
			Honey:      &hVal,
			BodyColor:  bodyColor,
			RoofColor:  roofColor,
			HoneyColor: honeyColor,
			Seed:       seed,
		}

		rep, err := authorseamrepair.WriteMeshBeehiveGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbhvResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshbeehive"},
			MeshBeehiveReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, boxes=%d, honey=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Boxes, rep.Honey, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
