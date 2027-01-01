package meshbo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/paper"
)

var MeshbookshelfCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbookshelf",
	Summary: "Generate procedural RPG library, tavern, wizard, industrial, and modern bookshelf GLBs with book rows, and a towering wizard bookcase with its ladder, a Victorian glass-front bookcase, a rustic one, and a study's bookcase full of titled books",
	Define:  mbksDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"wizard-ladder", "wizard"}, {"victorian", "victorian"}, {"rustic", "rustic"}},
	Command: mbkcsCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"study", "study"}},
	Command: mbksStudyCommand,
})

// mbksStudyCommand builds the bookcase of a study: planed wood under a cornice, close rows of books with their titles on rounded spines, sets in one binding, some leaning and some on their side.
var mbksStudyCommand = propkit.Command(propkit.Spec{
	Kind:    "bookshelf",
	Summary: "Generate a wooden bookcase full of books with titles on their spines, and vases, a bowl, a plant, a print and a box among them",
	Styles:  paper.ShelfStyles,
	Numbers: []propkit.Number{
		{Name: "width", Usage: "overall bookcase `width` in meters (0 = style default)", Min: 0.3, Max: 6},
		{Name: "depth", Usage: "overall bookcase `depth` in meters (0 = style default)", Min: 0.2, Max: 1},
		{Name: "height", Usage: "overall bookcase `height` in meters (0 = style default)", Min: 0.6, Max: 5},
		{Name: "shelves", Usage: "number of horizontal shelf `tiers` (0 = as many as fit)", Min: 1, Max: 12},
		{Name: "fill", Usage: "how `full` the shelves are, from 0 to 1", Default: 0.9, Min: 0, Max: 1},
		{Name: "props", Usage: "`share` of the shelves, from 0 to 1, on which a vase, bowl, plant, print or box stands beside the books", Default: 0.6, Min: 0, Max: 1},
	},
	Colors: []propkit.Color{
		{Name: "wood-color", Usage: "`color` #rrggbb of the wood"},
		{Name: "book-colors", Usage: "`colors` #rrggbb of the bindings, up to 16 with commas between them", Most: 16},
		{Name: "prop-colors", Usage: "`colors` #rrggbb of the pottery, up to 6 with commas between them", Most: 6},
	},
	Build: paper.Bookshelf,
})

type mbksResult struct {
	clikit.Result
	authormeshislands.MeshBookshelfReport
}

func mbksDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshislands.DefaultMeshBookshelfOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		shelves    int
		fill       float64
		woodColor  string
		bookColor1 string
		bookColor2 string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bookshelf `style`: library, tavern, wizard, industrial, or modern")
	fs.Float64Var(&width, "width", defaults.Width, "overall bookcase `width` in meters (0.3..12)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall bookcase `depth` in meters (0.15..4)")
	fs.Float64Var(&height, "height", defaults.Height, "overall bookcase `height` in meters (0.5..12)")
	fs.IntVar(&shelves, "shelves", defaults.Shelves, "number of horizontal shelf `tiers` (2..8)")
	fs.Float64Var(&fill, "fill", defaults.Fill, "book fill `density` across shelves (0..1; 0 for empty shelf)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "frame material base `color` in #RRGGBB hex")
	fs.StringVar(&bookColor1, "book-color1", defaults.BookColor1, "primary book cover `color` in #RRGGBB hex")
	fs.StringVar(&bookColor2, "book-color2", defaults.BookColor2, "secondary book cover `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for book layout, heights, tilts, and colors")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bookshelf takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bookshelf needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "library", "tavern", "wizard", "industrial", "modern":
		default:
			return clikit.Usagef("-style must be library, tavern, wizard, industrial, or modern, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.3 || width > 12 {
			return clikit.Usagef("-width must be in [0.3, 12], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.15 || depth > 4 {
			return clikit.Usagef("-depth must be in [0.15, 4], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.5 || height > 12 {
			return clikit.Usagef("-height must be in [0.5, 12], got %v", height)
		}
		if shelves < 2 || shelves > 8 {
			return clikit.Usagef("-shelves must be in [2, 8], got %d", shelves)
		}
		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < 0 || fill > 1 {
			return clikit.Usagef("-fill must be in [0, 1], got %v", fill)
		}

		opts := authormeshislands.MeshBookshelfOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Shelves:    shelves,
			Fill:       fill,
			WoodColor:  woodColor,
			BookColor1: bookColor1,
			BookColor2: bookColor2,
			Seed:       seed,
		}

		rep, err := authormeshislands.WriteMeshBookshelfGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbksResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshbookshelf"},
			MeshBookshelfReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, shelves=%d, fill=%.2f, books=%d, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Shelves, rep.Fill, rep.Books, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
