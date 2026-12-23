package meshra

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshradarCommand = &clikit.Command{
	Name:    "meshradar",
	Summary: "Generate procedural parabolic satellite dish, military surveillance radar, naval scanner, rooftop dish, and deep-space radio telescope GLBs",
	Define:  mrdrDefine,
}

type mrdrResult struct {
	clikit.Result
	authormeshrocket.MeshRadarReport
}

func mrdrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshRadarOptions()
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
			return clikit.Usagef("gen mesh radar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radar needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "dish", "military", "naval", "rooftop", "observatory":
		default:
			return clikit.Usagef("-style must be dish, military, naval, rooftop, or observatory, got %q", style)
		}

		radiusExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "radius" {
				radiusExplicit = true
			}
		})
		if radiusExplicit {
			if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.15 || radius > 25.0 {
				return clikit.Usagef("-radius must be finite and in [0.15, 25.0], got %v", radius)
			}
		} else {
			radius = authormeshrocket.MeshRadarStyleDefaultRadius(style)
		}

		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
			return clikit.Usagef("-yaw must be finite and in [-180, 180], got %v", yaw)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < 0 || elevation > 85 {
			return clikit.Usagef("-elevation must be finite and in [0, 85], got %v", elevation)
		}

		opts := authormeshrocket.MeshRadarOptions{
			Style:       style,
			Radius:      radius,
			Yaw:         yaw,
			Elevation:   elevation,
			DishColor:   dishColor,
			BaseColor:   baseColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshrocket.WriteMeshRadarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshradar"},
			MeshRadarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2f, yaw=%.1f, elev=%.1f, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Yaw, rep.Elevation, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
