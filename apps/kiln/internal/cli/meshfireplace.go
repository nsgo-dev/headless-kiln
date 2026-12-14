package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshfireplaceCommand = &command{
	name:    "meshfireplace",
	summary: "Generate procedural stone hearths, Victorian mantels, cast-iron wood stoves, blacksmith forges, and modern fireplaces",
	define:  mfplDefine,
}

type mfplResult struct {
	result
	author.MeshFireplaceReport
}

func mfplDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshFireplaceOptions()
	var (
		outPath    string
		style      string
		width      float64
		height     float64
		lit        bool
		chimney    bool
		stoneColor string
		trimColor  string
		fireColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "fireplace `style`: stone, victorian, stove, forge, or modern")
	fs.Float64Var(&width, "width", defaults.Width, "overall fireplace `width` in meters (> 0; auto-scaled compact for stove when unset)")
	fs.Float64Var(&height, "height", defaults.Height, "overall chimney/surround `height` in meters (> 0; auto-scaled compact for stove when unset)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate glowing fire logs/coals and flame core inside the firebox")
	fs.BoolVar(&chimney, "chimney", defaults.Chimney, "include upper tapered chimney breast, smoke hood, or stovepipe flue")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "stone/body material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "mantel/trim material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&fireColor, "fire-color", defaults.FireColor, "emissive fire/ember `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic stone, coal, and flame variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshfireplace takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshfireplace needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "stone", "victorian", "stove", "forge", "modern":
		default:
			return usagef("-style must be stone, victorian, stove, forge, or modern, got %q", style)
		}

		widthSet := false
		heightSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})

		defW, defH := author.MeshFireplaceStyleDefaults(style)
		if !widthSet {
			width = defW
		}
		if !heightSet {
			height = defH
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}

		opts := author.MeshFireplaceOptions{
			Style:      style,
			Width:      width,
			Height:     height,
			Lit:        lit,
			Chimney:    chimney,
			StoneColor: stoneColor,
			TrimColor:  trimColor,
			FireColor:  fireColor,
			Seed:       seed,
		}

		rep, err := author.WriteMeshFireplaceGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfplResult{
			result:              result{Version: jsonVersion, Command: "meshfireplace"},
			MeshFireplaceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, width=%.2fm, height=%.2fm, lit=%v, chimney=%v, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Lit, rep.Chimney, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
