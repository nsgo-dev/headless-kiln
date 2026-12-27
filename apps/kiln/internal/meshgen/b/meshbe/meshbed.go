package meshbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbedCommand = &clikit.Command{
	Name:    "meshbed",
	Summary: "Generate procedural RPG inn, canopy, bunk, bedroll, and sci-fi berth bed GLBs",
	Define:  mbedDefine,
}

type mbedResult struct {
	clikit.Result
	authorseamrepair.MeshBedReport
}

func mbedDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBedOptions()
	var (
		outPath      string
		style        string
		length       float64
		width        float64
		pillows      int
		blanket      bool
		frameColor   string
		sheetColor   string
		blanketColor string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bed `style`: inn, canopy, bunk, bedroll, or scifi; kiln gen mesh bunkbed and kiln gen mesh canopybed are the full versions of bunk and canopy; kiln gen mesh sleepingbag is the full version of bedroll")
	fs.Float64Var(&length, "length", defaults.Length, "bed `length` in meters (0.6..8.0)")
	fs.Float64Var(&width, "width", defaults.Width, "bed `width` in meters (0.4..8.0)")
	fs.IntVar(&pillows, "pillows", defaults.Pillows, "number of `pillows` (0..2)")
	fs.BoolVar(&blanket, "blanket", defaults.Blanket, "add draped folded blanket layer over the lower mattress")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.StringVar(&sheetColor, "sheet-color", defaults.SheetColor, "sheet and pillow material `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.StringVar(&blanketColor, "blanket-color", defaults.BlanketColor, "blanket material `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle cushion variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "inn", "canopy", "bunk", "bedroll", "scifi":
		default:
			return clikit.Usagef("-style must be inn, canopy, bunk, bedroll, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.6 || length > 8.0 {
			return clikit.Usagef("-length must be in [0.6, 8.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.4 || width > 8.0 {
			return clikit.Usagef("-width must be in [0.4, 8.0], got %v", width)
		}
		if pillows < 0 || pillows > 2 {
			return clikit.Usagef("-pillows must be in [0, 2], got %d", pillows)
		}

		opts := authorseamrepair.MeshBedOptions{
			Style:        style,
			Length:       length,
			Width:        width,
			Pillows:      pillows,
			Blanket:      blanket,
			FrameColor:   frameColor,
			SheetColor:   sheetColor,
			BlanketColor: blanketColor,
			Seed:         seed,
		}

		rep, err := authorseamrepair.WriteMeshBedGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbedResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshbed"},
			MeshBedReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, width=%.2f, pillows=%d, blanket=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Pillows, rep.Blanket, len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
