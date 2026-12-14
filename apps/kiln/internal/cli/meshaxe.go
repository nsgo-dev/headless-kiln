package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshaxeCommand = &command{
	name:    "meshaxe",
	summary: "Generate a grip-centered procedural 3D axe, greataxe, hatchet, halberd, or sci-fi plasma axe GLB",
	define:  maxeDefine,
}

type maxeResult struct {
	result
	author.MeshAxeReport
}

func maxeDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshAxeOptions()
	var (
		outPath    string
		style      string
		length     float64
		headSize   float64
		bladeColor string
		haftColor  string
		gripColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "axe `style`: battleaxe, greataxe, hatchet, halberd, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "total weapon `length` in metres (0 = style default: 0.95m battleaxe/scifi, 1.55m greataxe, 2.10m halberd, 0.45m hatchet)")
	fs.Float64Var(&headSize, "head-size", defaults.HeadSize, "blade head `scale` multiplier in [0.5, 2.0]")
	fs.StringVar(&bladeColor, "blade-color", "", "optional `#RRGGBB` blade steel or sci-fi emissive energy colour")
	fs.StringVar(&haftColor, "haft-color", "", "optional `#RRGGBB` shaft/haft colour")
	fs.StringVar(&gripColor, "grip-color", "", "optional `#RRGGBB` leather/tactical grip colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshaxe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshaxe needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be finite and >= 0, got %v", length)
		}
		if length > 0 && (length < 0.2 || length > 4.0) {
			return usagef("-length must be in [0.2, 4.0] or 0 for style default, got %v", length)
		}
		if math.IsNaN(headSize) || math.IsInf(headSize, 0) || headSize < 0.5 || headSize > 2.0 {
			return usagef("-head-size must be in [0.5, 2.0], got %v", headSize)
		}

		opts := author.MeshAxeOptions{
			Style:      author.MeshAxeStyle(strings.ToLower(strings.TrimSpace(style))),
			Length:     length,
			HeadSize:   headSize,
			BladeColor: bladeColor,
			HaftColor:  haftColor,
			GripColor:  gripColor,
			Seed:       seed,
		}

		rep, err := author.WriteMeshAxeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := maxeResult{
			result:        result{Version: jsonVersion, Command: "meshaxe"},
			MeshAxeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%.3gm, head-size=%.2g, %d verts, %d tris, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Length, rep.HeadSize,
				rep.Vertices, rep.Triangles, rep.Bounds.Min[1], rep.Bounds.Max[1])
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
