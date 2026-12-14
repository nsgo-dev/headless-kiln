package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshspearCommand = &command{
	name:    "meshspear",
	summary: "Generate grip-centered procedural polearm GLBs (spear, lance, trident, glaive, scifi)",
	define:  msprDefine,
}

type msprResult struct {
	result
	author.MeshSpearReport
}

func msprDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSpearOptions()
	var (
		outPath    string
		style      string
		length     float64
		bladeColor string
		shaftColor string
		gripColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "polearm `style`: spear, lance, trident, glaive, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "total weapon `length` in meters (> 0)")
	fs.StringVar(&bladeColor, "blade-color", defaults.BladeColor, "blade and metal/emissive `color` in #RRGGBB hex")
	fs.StringVar(&shaftColor, "shaft-color", defaults.ShaftColor, "shaft `color` in #RRGGBB hex")
	fs.StringVar(&gripColor, "grip-color", defaults.GripColor, "grip wrap `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle weapon variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshspear takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshspear needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "spear", "lance", "trident", "glaive", "scifi":
		default:
			return usagef("-style must be spear, lance, trident, glaive, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return usagef("-length must be finite and > 0, got %v", length)
		}

		opts := author.MeshSpearOptions{
			Style:      style,
			Length:     length,
			BladeColor: bladeColor,
			ShaftColor: shaftColor,
			GripColor:  gripColor,
			Seed:       seed,
		}

		rep, err := author.WriteMeshSpearGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msprResult{
			result:          result{Version: jsonVersion, Command: "meshspear"},
			MeshSpearReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
