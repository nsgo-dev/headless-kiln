package meshbi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbillboardCommand = &clikit.Command{
	Name:    "meshbillboard",
	Summary: "Generate crossed-card, star-card, and clumped foliage billboard GLBs",
	Define:  mblbDefine,
}

type mblbResult struct {
	clikit.Result
	authorseamrepair.MeshBillboardReport
}

func mblbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBillboardOptions()
	var (
		outPath      string
		layout       string
		cards        int
		width        float64
		height       float64
		subdivY      int
		bend         float64
		spread       float64
		normalMode   string
		doubleSided  bool
		backfaces    bool
		windColors   bool
		color        string
		materialName string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&layout, "layout", defaults.Layout, "card `layout`: single, cross, star, or clump; the cards are plain, and kiln billboard -mode cross makes cards with the picture of a model; kiln gen mesh billboardprop makes advertising billboards")
	fs.IntVar(&cards, "cards", defaults.Cards, "number of `cards` (0 uses layout default: 1 single, 2 cross, 3 star, 5 clump; star 2..12, clump 2..16)")
	fs.Float64Var(&width, "width", defaults.Width, "card `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "card `height` in meters (> 0)")
	fs.IntVar(&subdivY, "subdiv-y", defaults.SubdivY, "vertical quad `subdivisions` (1..8)")
	fs.Float64Var(&bend, "bend", defaults.Bend, "quadratic `bend` along card forward axis (-1..1)")
	fs.Float64Var(&spread, "spread", defaults.Spread, "scatter `radius` in meters for clump layout (>= 0)")
	fs.StringVar(&normalMode, "normal-mode", defaults.NormalMode, "vertex normal `mode`: up, radial, or face")
	fs.BoolVar(&doubleSided, "double-sided", defaults.DoubleSided, "set glTF material doubleSided flag")
	fs.BoolVar(&backfaces, "backfaces", defaults.Backfaces, "duplicate back-facing triangles with inverted normals")
	fs.BoolVar(&windColors, "wind-colors", defaults.WindColors, "write COLOR_0 root-to-tip wind-sway gradient (0 at root to 1 at tips), which viewers multiply into the base color")
	fs.StringVar(&color, "base-color", defaults.BaseColor, "material base `color` in #RRGGBB hex")
	fs.StringVar(&materialName, "material", defaults.MaterialName, "glTF material `name`")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for clump layout")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh billboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh billboard needs -o <output.glb>")
		}

		layout = strings.ToLower(strings.TrimSpace(layout))
		switch layout {
		case "single":
			if cards != 0 && cards != 1 {
				return clikit.Usagef("-cards must be 0 or 1 for single layout, got %d", cards)
			}
		case "cross":
			if cards != 0 && cards != 2 {
				return clikit.Usagef("-cards must be 0 or 2 for cross layout, got %d", cards)
			}
		case "star":
			if cards != 0 && (cards < 2 || cards > 12) {
				return clikit.Usagef("-cards must be in [2, 12] for star layout, got %d", cards)
			}
		case "clump":
			if cards != 0 && (cards < 2 || cards > 16) {
				return clikit.Usagef("-cards must be in [2, 16] for clump layout, got %d", cards)
			}
		default:
			return clikit.Usagef("-layout must be single, cross, star, or clump, got %q", layout)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if subdivY < 1 || subdivY > 8 {
			return clikit.Usagef("-subdiv-y must be in [1, 8], got %d", subdivY)
		}
		if math.IsNaN(bend) || math.IsInf(bend, 0) || bend < -1 || bend > 1 {
			return clikit.Usagef("-bend must be in [-1, 1], got %v", bend)
		}
		if math.IsNaN(spread) || math.IsInf(spread, 0) || spread < 0 {
			return clikit.Usagef("-spread must be finite and >= 0, got %v", spread)
		}

		normalMode = strings.ToLower(strings.TrimSpace(normalMode))
		switch normalMode {
		case "up", "radial", "face":
		default:
			return clikit.Usagef("-normal-mode must be up, radial, or face, got %q", normalMode)
		}

		opts := authorseamrepair.MeshBillboardOptions{
			Layout:       layout,
			Cards:        cards,
			Width:        width,
			Height:       height,
			SubdivY:      subdivY,
			Bend:         bend,
			Spread:       spread,
			NormalMode:   normalMode,
			DoubleSided:  doubleSided,
			Backfaces:    backfaces,
			WindColors:   windColors,
			BaseColor:    color,
			MaterialName: materialName,
			Seed:         seed,
		}

		rep, err := authorseamrepair.WriteMeshBillboardGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblbResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshbillboard"},
			MeshBillboardReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (layout=%s, cards=%d, subdivY=%d, normals=%s, verts=%d, tris=%d)\n",
				rep.Output, rep.Layout, rep.Cards, rep.SubdivY, rep.NormalMode, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
