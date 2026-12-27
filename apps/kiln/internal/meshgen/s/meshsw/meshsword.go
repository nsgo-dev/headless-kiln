package meshsw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshswordCommand = &clikit.Command{
	Name:    "meshsword",
	Summary: "Generate grip-centered RPG melee weapon GLBs (broadsword, katana, greatsword, dagger, scifi)",
	Define:  mswdDefine,
}

type mswdResult struct {
	clikit.Result
	authormeshchair.MeshSwordReport
}

func mswdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshSwordOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "weapon `style`: broadsword, katana, greatsword, dagger, or scifi; kiln gen mesh dagger is the full version of dagger; kiln gen mesh katana is the full version of katana and kiln gen mesh greatsword of greatsword")
	fs.Float64Var(&length, "length", defaults.Length, "overall `length` in meters (0 uses style default)")
	fs.Float64Var(&bladeWidth, "blade-width", defaults.BladeWidth, "blade `width` in meters (0 uses style default)")
	fs.StringVar(&bladeColor, "blade-color", defaults.BladeColor, "blade `color` in #RRGGBB hex (default #d0d6dc, or #33ddff for scifi)")
	fs.StringVar(&guardColor, "guard-color", defaults.GuardColor, "guard and pommel `color` in #RRGGBB hex")
	fs.StringVar(&gripColor, "grip-color", defaults.GripColor, "grip `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh sword takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh sword needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "broadsword", "katana", "greatsword", "dagger", "scifi":
		default:
			return clikit.Usagef("-style must be broadsword, katana, greatsword, dagger, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(bladeWidth) || math.IsInf(bladeWidth, 0) || bladeWidth < 0 {
			return clikit.Usagef("-blade-width must be finite and >= 0, got %v", bladeWidth)
		}

		opts := authormeshchair.MeshSwordOptions{
			Style:      style,
			Length:     length,
			BladeWidth: bladeWidth,
			BladeColor: bladeColor,
			GuardColor: guardColor,
			GripColor:  gripColor,
		}

		rep, err := authormeshchair.WriteMeshSwordGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mswdResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsword"},
			MeshSwordReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
