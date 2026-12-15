package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshstagecoachCommand = &command{
	name:    "meshstagecoach",
	summary: "Generate procedural Wild West stagecoach, royal carriage, gothic hearse, armored escort, and mail coach GLBs",
	define:  mstcDefine,
}

type mstcResult struct {
	result
	author.MeshStagecoachReport
}

func mstcDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshStagecoachOptions()
	var (
		outPath          string
		preset           string
		length           float64
		width            float64
		height           float64
		rearWheelRadius  float64
		frontWheelRadius float64
		spokes           int
		lanterns         bool
		luggage          bool
		segments         int
		seed             int64
		bodyColor        string
		trimColor        string
		woodColor        string
		ironColor        string
		glassColor       string
		lightColor       string
		asJSON           bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "coach `preset`: western, royal, gothic, armored, or mail")
	fs.Float64Var(&length, "length", defaults.Length, "overall coach `length` in meters (0 uses preset default, otherwise 2.0..12.0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall coach `width` in meters (0 uses preset default, otherwise 1.2..4.5)")
	fs.Float64Var(&height, "height", defaults.Height, "overall coach `height` in meters (0 uses preset default, otherwise 1.6..5.0)")
	fs.Float64Var(&rearWheelRadius, "rear-wheel-radius", defaults.RearWheelRadius, "rear wheel `radius` in meters (0 uses preset default, otherwise 0.25..1.50)")
	fs.Float64Var(&frontWheelRadius, "front-wheel-radius", defaults.FrontWheelRadius, "front wheel `radius` in meters (0 uses preset default, otherwise 0.25..1.50)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "wheel spoke `count` (0 uses preset default, otherwise 6..24)")
	fs.BoolVar(&lanterns, "lanterns", defaults.Lanterns, "mount brass/iron carriage lanterns with emissive glow")
	fs.BoolVar(&luggage, "luggage", defaults.Luggage, "include strapped rooftop trunks or rear cargo coffers")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, hubs, and arches (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle wheel and luggage variation")
	fs.StringVar(&bodyColor, "body-color", "", "coach cabin `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", "", "gold/brass trim and molding `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&woodColor, "wood-color", "", "spoked wheel and chassis wood `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&ironColor, "iron-color", "", "forged iron tire, spring, and rack `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted carriage window glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive carriage lantern glow `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshstagecoach takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshstagecoach needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case author.MeshStagecoachPresetWestern,
			author.MeshStagecoachPresetRoyal,
			author.MeshStagecoachPresetGothic,
			author.MeshStagecoachPresetArmored,
			author.MeshStagecoachPresetMail:
		default:
			return usagef("-preset must be western, royal, gothic, armored, or mail, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 2.0 || length > 12.0)) {
			return usagef("-length must be 0 or finite in [2.0, 12.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 1.2 || width > 4.5)) {
			return usagef("-width must be 0 or finite in [1.2, 4.5], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 1.6 || height > 5.0)) {
			return usagef("-height must be 0 or finite in [1.6, 5.0], got %v", height)
		}
		if math.IsNaN(rearWheelRadius) || math.IsInf(rearWheelRadius, 0) || (rearWheelRadius != 0 && (rearWheelRadius < 0.25 || rearWheelRadius > 1.50)) {
			return usagef("-rear-wheel-radius must be 0 or finite in [0.25, 1.50], got %v", rearWheelRadius)
		}
		if math.IsNaN(frontWheelRadius) || math.IsInf(frontWheelRadius, 0) || (frontWheelRadius != 0 && (frontWheelRadius < 0.25 || frontWheelRadius > 1.50)) {
			return usagef("-front-wheel-radius must be 0 or finite in [0.25, 1.50], got %v", frontWheelRadius)
		}
		if spokes != 0 && (spokes < 6 || spokes > 24) {
			return usagef("-spokes must be 0 or in [6, 24], got %d", spokes)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshStagecoachOptions{
			Preset:           preset,
			Length:           length,
			Width:            width,
			Height:           height,
			RearWheelRadius:  rearWheelRadius,
			FrontWheelRadius: frontWheelRadius,
			Spokes:           spokes,
			Lanterns:         lanterns,
			Luggage:          luggage,
			Segments:         segments,
			Seed:             seed,
			BodyColor:        bodyColor,
			TrimColor:        trimColor,
			WoodColor:        woodColor,
			IronColor:        ironColor,
			GlassColor:       glassColor,
			LightColor:       lightColor,
		}

		rep, err := author.WriteStagecoachGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstcResult{
			result:               result{Version: jsonVersion, Command: "meshstagecoach"},
			MeshStagecoachReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, wheels=%.2f/%.2f, spokes=%d, lanterns=%t, luggage=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.RearWheelRadius, rep.FrontWheelRadius,
				rep.Spokes, rep.Lanterns, rep.Luggage, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
