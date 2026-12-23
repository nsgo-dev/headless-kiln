package meshta

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtankCommand = &clikit.Command{
	Name:    "meshtank",
	Summary: "Generate procedural armored tank and IFV vehicle GLBs (mbt, ww2, heavy, hover, ifv)",
	Define:  mtnkDefine,
}

type mtnkResult struct {
	clikit.Result
	authormeshtelevision.MeshTankReport
}

func mtnkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshTankOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		barrelLength float64
		turretYaw    float64
		barrelPitch  float64
		wheelCount   int
		segments     int
		armorColor   string
		trackColor   string
		gunColor     string
		accentColor  string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "tank `preset`: mbt, ww2, heavy, hover, or ifv")
	fs.Float64Var(&length, "length", defaults.Length, "hull `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall hull-and-turret `height` in meters (> 0)")
	fs.Float64Var(&barrelLength, "barrel-length", defaults.BarrelLength, "main cannon `length` in meters (> 0)")
	fs.Float64Var(&turretYaw, "turret-yaw", defaults.TurretYaw, "turret rotation `angle` in degrees")
	fs.Float64Var(&barrelPitch, "barrel-pitch", defaults.BarrelPitch, "cannon elevation `angle` in degrees (-15..45)")
	fs.IntVar(&wheelCount, "wheel-count", defaults.WheelCount, "road `wheels` per side (3..10)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, barrels, and domes (8..48)")
	fs.StringVar(&armorColor, "armor-color", defaults.ArmorColor, "hull and turret armor `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trackColor, "track-color", defaults.TrackColor, "tread, road-wheel, and thruster-cowling `color` in #RRGGBB hex")
	fs.StringVar(&gunColor, "gun-color", defaults.GunColor, "cannon barrel and mechanical hardware `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive optics, headlights, and hover-vent `color` in #RRGGBB hex (empty uses preset default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tank takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tank needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "mbt", "ww2", "heavy", "hover", "ifv":
		default:
			return clikit.Usagef("-preset must be mbt, ww2, heavy, hover, or ifv, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(barrelLength) || math.IsInf(barrelLength, 0) || barrelLength <= 0 {
			return clikit.Usagef("-barrel-length must be finite and > 0, got %v", barrelLength)
		}
		if math.IsNaN(turretYaw) || math.IsInf(turretYaw, 0) {
			return clikit.Usagef("-turret-yaw must be finite, got %v", turretYaw)
		}
		if math.IsNaN(barrelPitch) || math.IsInf(barrelPitch, 0) || barrelPitch < -15 || barrelPitch > 45 {
			return clikit.Usagef("-barrel-pitch must be in [-15, 45], got %v", barrelPitch)
		}
		if wheelCount < 3 || wheelCount > 10 {
			return clikit.Usagef("-wheel-count must be in [3, 10], got %d", wheelCount)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshtelevision.MeshTankOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			BarrelLength: barrelLength,
			TurretYaw:    turretYaw,
			BarrelPitch:  barrelPitch,
			WheelCount:   wheelCount,
			Segments:     segments,
			Seed:         seed,
			ArmorColor:   armorColor,
			TrackColor:   trackColor,
			GunColor:     gunColor,
			AccentColor:  accentColor,
		}

		rep, err := authormeshtelevision.WriteMeshTankGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtnkResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshtank"},
			MeshTankReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, barrel=%.2f, yaw=%.1f, pitch=%.1f, wheels=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.BarrelLength,
				rep.TurretYaw, rep.BarrelPitch, rep.WheelCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
