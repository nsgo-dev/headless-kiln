package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshswordCommand = &command{
	name:    "meshsword",
	summary: "Generate grip-centered RPG melee weapon GLBs (broadsword, katana, greatsword, dagger, scifi)",
	define:  mswdDefine,
}

type mswdResult struct {
	result
	author.MeshSwordReport
}

func mswdDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSwordOptions()
	var (
		outPath    string
		style      string
		length     float64
		bladeWidth float64
		bladeColor string
		guardColor string
		gripColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "weapon `style`: broadsword, katana, greatsword, dagger, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall `length` in meters (0 uses style default)")
	fs.Float64Var(&bladeWidth, "blade-width", defaults.BladeWidth, "blade `width` in meters (0 uses style default)")
	fs.StringVar(&bladeColor, "blade-color", defaults.BladeColor, "blade `color` in #RRGGBB hex (default #d0d6dc, or #33ddff for scifi)")
	fs.StringVar(&guardColor, "guard-color", defaults.GuardColor, "guard and pommel `color` in #RRGGBB hex")
	fs.StringVar(&gripColor, "grip-color", defaults.GripColor, "grip `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshsword takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshsword needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "broadsword", "katana", "greatsword", "dagger", "scifi":
		default:
			return usagef("-style must be broadsword, katana, greatsword, dagger, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(bladeWidth) || math.IsInf(bladeWidth, 0) || bladeWidth < 0 {
			return usagef("-blade-width must be finite and >= 0, got %v", bladeWidth)
		}

		opts := author.MeshSwordOptions{
			Style:      style,
			Length:     length,
			BladeWidth: bladeWidth,
			BladeColor: bladeColor,
			GuardColor: guardColor,
			GripColor:  gripColor,
		}

		rep, err := author.WriteMeshSwordGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswdResult{
			result:          result{Version: jsonVersion, Command: "meshsword"},
			MeshSwordReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
