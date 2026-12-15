package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtunnelCommand = &command{
	name:    "meshtunnel",
	summary: "Generate procedural modular timber mineshaft, brick sewer, metro tube, highway road, and sci-fi corridor tunnel GLBs",
	define:  mtnlDefine,
}

type mtnlResult struct {
	result
	author.MeshTunnelReport
}

func mtnlDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTunnelOptions()
	var (
		outPath   string
		style     string
		length    float64
		width     float64
		height    float64
		ribs      int
		lit       bool
		wallColor string
		ribColor  string
		glowColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "tunnel `style`: mine, sewer, metro, highway, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "tunnel module `length` along Z in meters (1.0..40.0)")
	fs.Float64Var(&width, "width", defaults.Width, "tunnel interior `width` along X in meters (1.5..20.0)")
	fs.Float64Var(&height, "height", defaults.Height, "tunnel interior `height` along Y in meters (1.8..16.0)")
	fs.IntVar(&ribs, "ribs", defaults.Ribs, "number of structural arch or timber support `ribs` along length (2..12)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "include glowing emissive ceiling or wall light fixtures")
	fs.StringVar(&wallColor, "wall-color", "", "primary wall/vault base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&ribColor, "rib-color", "", "structural rib/timber/steel `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive light fixture `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshtunnel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtunnel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "mine", "sewer", "metro", "highway", "scifi":
		default:
			return usagef("-style must be mine, sewer, metro, highway, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.0 || length > 40.0 {
			return usagef("-length must be finite and in [1.0, 40.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 1.5 || width > 20.0 {
			return usagef("-width must be finite and in [1.5, 20.0], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.8 || height > 16.0 {
			return usagef("-height must be finite and in [1.8, 16.0], got %v", height)
		}
		if ribs < 2 || ribs > 12 {
			return usagef("-ribs must be in [2, 12], got %d", ribs)
		}

		opts := author.MeshTunnelOptions{
			Style:     style,
			Length:    length,
			Width:     width,
			Height:    height,
			Ribs:      ribs,
			Lit:       lit,
			WallColor: wallColor,
			RibColor:  ribColor,
			GlowColor: glowColor,
		}

		rep, err := author.WriteMeshTunnelGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnlResult{
			result:           result{Version: jsonVersion, Command: "meshtunnel"},
			MeshTunnelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, ribs=%d, lit=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Ribs, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
