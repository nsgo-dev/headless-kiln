package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshturretCommand = &command{
	name:    "meshturret",
	summary: "Generate procedural automated sentry, gatling minigun, missile launcher, laser beam, and Tesla coil defense turrets",
	define:  mtrtDefine,
}

type mtrtResult struct {
	result
	author.MeshTurretReport
}

func mtrtDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTurretOptions()
	var (
		outPath    string
		style      string
		height     float64
		yaw        float64
		pitch      float64
		glow       bool
		hullColor  string
		metalColor string
		glowColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "turret `style`: sentry, gatling, missile, laser, or tesla")
	fs.Float64Var(&height, "height", defaults.Height, "overall turret `height` in meters (0.40..12)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "turret head horizontal aim `degrees` (-180..180)")
	fs.Float64Var(&pitch, "pitch", defaults.Pitch, "weapon barrel vertical aim `degrees` (-30..60)")
	fs.BoolVar(&glow, "glow", defaults.Glow, "illuminate emissive sensor eye, laser core, and Tesla discharge orb")
	fs.StringVar(&hullColor, "hull-color", "", "armored hull `color` in #RRGGBB hex (default: style preset)")
	fs.StringVar(&metalColor, "metal-color", "", "gunmetal barrel and mechanical `color` in #RRGGBB hex (default: style preset)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive sensor and energy core `color` in #RRGGBB hex (default: style preset)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshturret takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshturret needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case author.MeshTurretStyleSentry, author.MeshTurretStyleGatling, author.MeshTurretStyleMissile, author.MeshTurretStyleLaser, author.MeshTurretStyleTesla:
		default:
			return usagef("-style must be sentry, gatling, missile, laser, or tesla, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < author.MinMeshTurretHeight || height > author.MaxMeshTurretHeight {
			return usagef("-height must be in [%.2f, %.2f], got %v", author.MinMeshTurretHeight, author.MaxMeshTurretHeight, height)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < author.MinMeshTurretYaw || yaw > author.MaxMeshTurretYaw {
			return usagef("-yaw must be in [%.0f, %.0f], got %v", author.MinMeshTurretYaw, author.MaxMeshTurretYaw, yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < author.MinMeshTurretPitch || pitch > author.MaxMeshTurretPitch {
			return usagef("-pitch must be in [%.0f, %.0f], got %v", author.MinMeshTurretPitch, author.MaxMeshTurretPitch, pitch)
		}

		opts := author.MeshTurretOptions{
			Style:      style,
			Height:     height,
			Yaw:        yaw,
			Pitch:      pitch,
			Glow:       glow,
			HullColor:  hullColor,
			MetalColor: metalColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}

		rep, err := author.WriteMeshTurretGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrtResult{
			result:           result{Version: jsonVersion, Command: "meshturret"},
			MeshTurretReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2fm, yaw=%.1f, pitch=%.1f, glow=%t, verts=%d, tris=%d, mats=%s)\n",
				rep.Output, rep.Style, rep.Height, rep.Yaw, rep.Pitch, rep.Glow,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
