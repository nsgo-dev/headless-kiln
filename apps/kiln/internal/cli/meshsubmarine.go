package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshsubmarineCommand = &command{
	name:    "meshsubmarine",
	summary: "Generate procedural research, naval, nautilus, bathyscaphe, and sci-fi submarine GLBs",
	define:  msubDefine,
}

type msubResult struct {
	result
	author.MeshSubmarineReport
}

func msubDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSubmarineOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		hullColor  string
		trimColor  string
		glassColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "submarine `style`: research, naval, nautilus, bathyscaphe, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters (0 uses style default: 5.5 for research/scifi, 18 for naval/nautilus, 4 for bathyscaphe)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate front floodlights and viewport glow")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "hull material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim and hardware `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "viewport glass `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshsubmarine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshsubmarine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "research", "naval", "nautilus", "bathyscaphe", "scifi":
		default:
			return usagef("-style must be research, naval, nautilus, bathyscaphe, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return usagef("-length must be finite and >= 0, got %v", length)
		}

		opts := author.MeshSubmarineOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			HullColor:  hullColor,
			TrimColor:  trimColor,
			GlassColor: glassColor,
		}

		rep, err := author.WriteMeshSubmarineGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msubResult{
			result:              result{Version: jsonVersion, Command: "meshsubmarine"},
			MeshSubmarineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, length=%g, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
