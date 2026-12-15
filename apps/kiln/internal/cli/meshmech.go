package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshmechCommand = &command{
	name:    "meshmech",
	summary: "Generate procedural battle-mech, scout walker, exo-loader, spider-mech, and siege walker GLBs (assault, scout, loader, spider, siege)",
	define:  mmchDefine,
}

type mmchResult struct {
	result
	author.MeshMechReport
}

func mmchDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshMechOptions()
	var (
		outPath     string
		preset      string
		height      float64
		torsoWidth  float64
		legLength   float64
		armLength   float64
		torsoYaw    float64
		weaponScale float64
		segments    int
		armorColor  string
		frameColor  string
		visorColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "mech `preset`: assault, scout, loader, spider, or siege")
	fs.Float64Var(&height, "height", defaults.Height, "overall mech `height` in meters (0 uses preset default)")
	fs.Float64Var(&torsoWidth, "torso-width", defaults.TorsoWidth, "torso width scale `factor` (0.4..2.5)")
	fs.Float64Var(&legLength, "leg-length", defaults.LegLength, "leg length scale `factor` (0.4..2.5)")
	fs.Float64Var(&armLength, "arm-length", defaults.ArmLength, "arm and weapon-mount length scale `factor` (0.4..2.5)")
	fs.Float64Var(&torsoYaw, "torso-yaw", defaults.TorsoYaw, "upper torso or turret yaw `degrees` around +Y")
	fs.Float64Var(&weaponScale, "weapon-scale", defaults.WeaponScale, "weapon size scale `factor` (0.3..2.5)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical joints, barrels, and domes (8..48)")
	fs.StringVar(&armorColor, "armor-color", defaults.ArmorColor, "painted armored hull `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "dark gunmetal frame and barrel `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&visorColor, "visor-color", defaults.VisorColor, "cockpit canopy and sensor optic `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "hazard and insignia trim `color` in #RRGGBB hex (empty uses preset default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle mechanical variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshmech takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshmech needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "assault", "scout", "loader", "spider", "siege":
		default:
			return usagef("-preset must be assault, scout, loader, spider, or siege, got %q", preset)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(torsoWidth) || math.IsInf(torsoWidth, 0) || torsoWidth < 0.4 || torsoWidth > 2.5 {
			return usagef("-torso-width must be in [0.4, 2.5], got %v", torsoWidth)
		}
		if math.IsNaN(legLength) || math.IsInf(legLength, 0) || legLength < 0.4 || legLength > 2.5 {
			return usagef("-leg-length must be in [0.4, 2.5], got %v", legLength)
		}
		if math.IsNaN(armLength) || math.IsInf(armLength, 0) || armLength < 0.4 || armLength > 2.5 {
			return usagef("-arm-length must be in [0.4, 2.5], got %v", armLength)
		}
		if math.IsNaN(torsoYaw) || math.IsInf(torsoYaw, 0) {
			return usagef("-torso-yaw must be finite, got %v", torsoYaw)
		}
		if math.IsNaN(weaponScale) || math.IsInf(weaponScale, 0) || weaponScale < 0.3 || weaponScale > 2.5 {
			return usagef("-weapon-scale must be in [0.3, 2.5], got %v", weaponScale)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshMechOptions{
			Preset:      preset,
			Height:      height,
			TorsoWidth:  torsoWidth,
			LegLength:   legLength,
			ArmLength:   armLength,
			TorsoYaw:    torsoYaw,
			WeaponScale: weaponScale,
			Segments:    segments,
			Seed:        seed,
			ArmorColor:  armorColor,
			FrameColor:  frameColor,
			VisorColor:  visorColor,
			AccentColor: accentColor,
		}

		rep, err := author.WriteMeshMechGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmchResult{
			result:         result{Version: jsonVersion, Command: "meshmech"},
			MeshMechReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, height=%.2f, yaw=%.1f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.TorsoYaw, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
