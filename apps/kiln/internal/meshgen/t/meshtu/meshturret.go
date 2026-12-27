package meshtu

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// MeshturretTypes are the types of kiln gen mesh turret that MeshturretCommand builds.
var MeshturretTypes = []string{authormeshuvcopy.MeshTurretStyleSentry, authormeshuvcopy.MeshTurretStyleGatling, authormeshuvcopy.MeshTurretStyleMissile, authormeshuvcopy.MeshTurretStyleLaser, authormeshuvcopy.MeshTurretStyleTesla}

// MeshturretCommand is the builder of MeshturretTypes: one model aimed by -yaw and -elev as it is built.
var MeshturretCommand = &clikit.Command{
	Name:    "meshturret",
	Summary: "Generate procedural automated sentry, gatling minigun, missile launcher, laser beam, and Tesla coil defense turrets",
	Define:  mtrtDefine,
}

// MeshturretBuilders build the types of kiln gen mesh turret that were kinds of their own, turretgun and laserturret, each in one piece.
var MeshturretBuilders = []clikit.Builder{
	{Styles: [][2]string{{"tripod-gatling", "sentry"}, {"autocannon", "autocannon"}, {"plasma", "plasma"}}, Command: mtgnCommand},
	{Styles: [][2]string{{"laser-sentry", "sentry"}, {"laser-ceiling", "ceiling"}, {"laser-orbital", "orbital"}}, Command: mlsrtCommand},
}

type mtrtResult struct {
	clikit.Result
	Type string `json:"type"`
	File string `json:"file"`
	authormeshuvcopy.MeshTurretReport
}

func mtrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTurretOptions()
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
	fs.StringVar(&style, "type", defaults.Style, "turret `type`: "+strings.Join(MeshturretTypes, ", "))
	fs.Float64Var(&height, "height", defaults.Height, "overall turret `height` in meters (0.40..12)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "turret head horizontal aim `degrees` (-180..180)")
	fs.Float64Var(&pitch, "elev", defaults.Pitch, "weapon barrel vertical aim `degrees` (-30..60)")
	fs.BoolVar(&glow, "lit", defaults.Glow, "illuminate emissive sensor eye, laser core, and Tesla discharge orb")
	fs.StringVar(&hullColor, "hull-color", "", "armored hull `color` in #RRGGBB hex (default: the type's own)")
	fs.StringVar(&metalColor, "metal-color", "", "gunmetal barrel and mechanical `color` in #RRGGBB hex (default: the type's own)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive sensor and energy core `color` in #RRGGBB hex (default: the type's own)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh turret takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh turret needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !slices.Contains(MeshturretTypes, style) {
			return clikit.Usagef("-type must be one of %s, got %q", strings.Join(MeshturretTypes, ", "), style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < authormeshuvcopy.MinMeshTurretHeight || height > authormeshuvcopy.MaxMeshTurretHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %v", authormeshuvcopy.MinMeshTurretHeight, authormeshuvcopy.MaxMeshTurretHeight, height)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < authormeshuvcopy.MinMeshTurretYaw || yaw > authormeshuvcopy.MaxMeshTurretYaw {
			return clikit.Usagef("-yaw must be in [%.0f, %.0f], got %v", authormeshuvcopy.MinMeshTurretYaw, authormeshuvcopy.MaxMeshTurretYaw, yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < authormeshuvcopy.MinMeshTurretPitch || pitch > authormeshuvcopy.MaxMeshTurretPitch {
			return clikit.Usagef("-elev must be in [%.0f, %.0f], got %v", authormeshuvcopy.MinMeshTurretPitch, authormeshuvcopy.MaxMeshTurretPitch, pitch)
		}

		opts := authormeshuvcopy.MeshTurretOptions{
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

		rep, err := authormeshuvcopy.WriteMeshTurretGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrtResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshturret"},
			Type:             rep.Style,
			File:             rep.Output,
			MeshTurretReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (type=%s, height=%.2fm, yaw=%.1f, pitch=%.1f, glow=%t, verts=%d, tris=%d, mats=%s)\n",
				rep.Output, rep.Style, rep.Height, rep.Yaw, rep.Pitch, rep.Glow,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
