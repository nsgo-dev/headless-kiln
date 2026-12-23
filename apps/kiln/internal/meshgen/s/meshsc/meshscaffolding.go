package meshsc

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshscaffoldingCommand = &clikit.Command{
	Name:    "meshscaffolding",
	Summary: "Generate procedural modular scaffolding (steel, timber, bamboo, rolling, stage) with decks, guardrails, and climbing ladder",
	Define:  mscfDefine,
}

type mscfResult struct {
	clikit.Result
	authormeshbook.MeshScaffoldingReport
}

func mscfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshScaffoldingOptions()
	var (
		outPath     string
		style       string
		bays        int
		floors      int
		bayWidth    float64
		depth       float64
		floorHeight float64
		ladder      bool
		rails       bool
		frameColor  string
		plankColor  string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "scaffolding `style`: steel, timber, bamboo, rolling, or stage")
	fs.IntVar(&bays, "bays", defaults.Bays, "horizontal bay `count` along X in [1, 6]")
	fs.IntVar(&floors, "floors", defaults.Floors, "vertical floor tier `count` along Y in [1, 6]")
	fs.Float64Var(&bayWidth, "bay-width", defaults.BayWidth, "modular bay `width` along X in metres (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "platform `depth` along Z in metres (> 0)")
	fs.Float64Var(&floorHeight, "floor-height", defaults.FloorHeight, "vertical tier `height` in metres (> 0)")
	fs.BoolVar(&ladder, "ladder", defaults.Ladder, "add vertical climbing access ladder connecting all floors")
	fs.BoolVar(&rails, "rails", defaults.Rails, "add safety guardrails and toe-boards along outer deck edges")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&plankColor, "plank-color", defaults.PlankColor, "deck plank material sRGB `#RRGGBB` base color (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle plank variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh scaffolding takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh scaffolding needs -o <output.glb>")
		}

		opts := authormeshbook.MeshScaffoldingOptions{
			Style:       style,
			Bays:        bays,
			Floors:      floors,
			BayWidth:    bayWidth,
			Depth:       depth,
			FloorHeight: floorHeight,
			Ladder:      ladder,
			Rails:       rails,
			FrameColor:  frameColor,
			PlankColor:  plankColor,
			Seed:        seed,
		}

		rep, err := authormeshbook.WriteMeshScaffoldingGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh scaffolding: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mscfResult{
			Result:                clikit.Result{Version: clikit.JSONVersion, Command: "meshscaffolding"},
			MeshScaffoldingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %dx%d bays/floors, %d verts, %d tris, ladder=%t, rails=%t)\n",
				rep.Output, rep.Style, rep.Bays, rep.Floors, rep.Vertices, rep.Triangles,
				rep.Ladder, rep.Rails)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
