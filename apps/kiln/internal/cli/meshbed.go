package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshbedCommand = &command{
	name:    "meshbed",
	summary: "Generate procedural RPG inn, canopy, bunk, bedroll, and sci-fi berth bed GLBs",
	define:  mbedDefine,
}

type mbedResult struct {
	result
	author.MeshBedReport
}

func mbedDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshBedOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "bed `style`: inn, canopy, bunk, bedroll, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "bed `length` in meters (0.6..8.0)")
	fs.Float64Var(&width, "width", defaults.Width, "bed `width` in meters (0.4..8.0)")
	fs.IntVar(&pillows, "pillows", defaults.Pillows, "number of `pillows` (0..2)")
	fs.BoolVar(&blanket, "blanket", defaults.Blanket, "add draped folded blanket layer over the lower mattress")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material `color` in #RRGGBB hex")
	fs.StringVar(&sheetColor, "sheet-color", defaults.SheetColor, "sheet and pillow material `color` in #RRGGBB hex")
	fs.StringVar(&blanketColor, "blanket-color", defaults.BlanketColor, "blanket material `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle cushion variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshbed takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbed needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "inn", "canopy", "bunk", "bedroll", "scifi":
		default:
			return usagef("-style must be inn, canopy, bunk, bedroll, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.6 || length > 8.0 {
			return usagef("-length must be in [0.6, 8.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.4 || width > 8.0 {
			return usagef("-width must be in [0.4, 8.0], got %v", width)
		}
		if pillows < 0 || pillows > 2 {
			return usagef("-pillows must be in [0, 2], got %d", pillows)
		}

		opts := author.MeshBedOptions{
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

		rep, err := author.WriteMeshBedGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbedResult{
			result:        result{Version: jsonVersion, Command: "meshbed"},
			MeshBedReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%.2f, width=%.2f, pillows=%d, blanket=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.Pillows, rep.Blanket, len(rep.Materials), rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
