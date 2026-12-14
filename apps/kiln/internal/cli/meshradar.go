package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshradarCommand = &command{
	name:    "meshradar",
	summary: "Generate procedural parabolic satellite dish, military surveillance radar, naval scanner, rooftop dish, and deep-space radio telescope GLBs",
	define:  mrdrDefine,
}

type mrdrResult struct {
	result
	author.MeshRadarReport
}

func mrdrDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshRadarOptions()
	var (
		outPath     string
		style       string
		radius      float64
		yaw         float64
		elevation   float64
		dishColor   string
		baseColor   string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "radar `style`: dish, military, naval, rooftop, or observatory")
	fs.Float64Var(&radius, "radius", defaults.Radius, "dish radius or scanner half-width in `meters` (0 uses style default: dish/military 1.5, naval 0.85, rooftop 0.45, observatory 4.0)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "azimuth rotation `angle` in degrees (-180..180)")
	fs.Float64Var(&elevation, "elevation", defaults.Elevation, "dish pitch tilt `angle` in degrees (0..85)")
	fs.StringVar(&dishColor, "dish-color", "", "dish or scanner base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&baseColor, "base-color", "", "pedestal or pier base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "feed-horn, trim, and counterweight accent `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshradar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshradar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "dish", "military", "naval", "rooftop", "observatory":
		default:
			return usagef("-style must be dish, military, naval, rooftop, or observatory, got %q", style)
		}

		radiusExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "radius" {
				radiusExplicit = true
			}
		})
		if radiusExplicit {
			if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.15 || radius > 25.0 {
				return usagef("-radius must be finite and in [0.15, 25.0], got %v", radius)
			}
		} else {
			radius = author.MeshRadarStyleDefaultRadius(style)
		}

		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
			return usagef("-yaw must be finite and in [-180, 180], got %v", yaw)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < 0 || elevation > 85 {
			return usagef("-elevation must be finite and in [0, 85], got %v", elevation)
		}

		opts := author.MeshRadarOptions{
			Style:       style,
			Radius:      radius,
			Yaw:         yaw,
			Elevation:   elevation,
			DishColor:   dishColor,
			BaseColor:   baseColor,
			AccentColor: accentColor,
		}

		rep, err := author.WriteMeshRadarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdrResult{
			result:          result{Version: jsonVersion, Command: "meshradar"},
			MeshRadarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, radius=%.2f, yaw=%.1f, elev=%.1f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Yaw, rep.Elevation, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
