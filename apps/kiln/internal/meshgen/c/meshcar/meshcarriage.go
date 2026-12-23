package meshcar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcarriageCommand = &clikit.Command{
	Name:    "meshcarriage",
	Summary: "Generate procedural historical and fantasy carriage GLBs (landau, hansom, fairytale, imperial, noble)",
	Define:  mcrgDefine,
}

type mcrgResult struct {
	clikit.Result
	authormeshcatapult.MeshCarriageReport
}

func mcrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCarriageOptions()
	var (
		outPath          string
		preset           string
		length           float64
		width            float64
		height           float64
		rearWheelRadius  float64
		frontWheelRadius float64
		spokes           int
		hoodOpen         float64
		lanterns         bool
		segments         int
		seed             int64
		bodyColor        string
		trimColor        string
		seatColor        string
		woodColor        string
		ironColor        string
		lightColor       string
		asJSON           bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "carriage `preset`: landau, hansom, fairytale, imperial, or noble")
	fs.Float64Var(&length, "length", defaults.Length, "overall carriage `length` in meters (0 uses preset default, otherwise 1.2..10.0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall track `width` in meters (0 uses preset default, otherwise 0.8..5.0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall carriage `height` in meters (0 uses preset default, otherwise 1.0..6.0)")
	fs.Float64Var(&rearWheelRadius, "rear-wheel-radius", defaults.RearWheelRadius, "rear spoked wheel `radius` in meters (0 uses preset default, otherwise 0.25..1.60)")
	fs.Float64Var(&frontWheelRadius, "front-wheel-radius", defaults.FrontWheelRadius, "front spoked wheel `radius` in meters (0 uses preset default, otherwise 0.20..1.40)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "spokes per wheel `count` (6..24)")
	fs.Float64Var(&hoodOpen, "hood-open", defaults.HoodOpen, "folding hood, apron door, or blind `open` amount (0..1)")
	fs.BoolVar(&lanterns, "lanterns", defaults.Lanterns, "include brass carriage lanterns with emissive glow")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle wheel and hardware variation")
	fs.StringVar(&bodyColor, "body-color", "", "lacquered/painted coach body `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", "", "gilded brass trim and finial `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", "", "tufted velvet upholstery and leather hood `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&woodColor, "wood-color", "", "wooden wheel spoke, shaft, and roof `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&ironColor, "iron-color", "", "forged iron wheel rim, axle, and spring `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive lantern and crystal window `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh carriage takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh carriage needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case authormeshcatapult.MeshCarriagePresetLandau,
			authormeshcatapult.MeshCarriagePresetHansom,
			authormeshcatapult.MeshCarriagePresetFairytale,
			authormeshcatapult.MeshCarriagePresetImperial,
			authormeshcatapult.MeshCarriagePresetNoble:
		default:
			return clikit.Usagef("-preset must be landau, hansom, fairytale, imperial, or noble, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 1.2 || length > 10.0)) {
			return clikit.Usagef("-length must be 0 or finite in [1.2, 10.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < 0.8 || width > 5.0)) {
			return clikit.Usagef("-width must be 0 or finite in [0.8, 5.0], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < 1.0 || height > 6.0)) {
			return clikit.Usagef("-height must be 0 or finite in [1.0, 6.0], got %v", height)
		}
		if math.IsNaN(rearWheelRadius) || math.IsInf(rearWheelRadius, 0) || (rearWheelRadius != 0 && (rearWheelRadius < 0.25 || rearWheelRadius > 1.60)) {
			return clikit.Usagef("-rear-wheel-radius must be 0 or finite in [0.25, 1.60], got %v", rearWheelRadius)
		}
		if math.IsNaN(frontWheelRadius) || math.IsInf(frontWheelRadius, 0) || (frontWheelRadius != 0 && (frontWheelRadius < 0.20 || frontWheelRadius > 1.40)) {
			return clikit.Usagef("-front-wheel-radius must be 0 or finite in [0.20, 1.40], got %v", frontWheelRadius)
		}
		if spokes < 6 || spokes > 24 {
			return clikit.Usagef("-spokes must be in [6, 24], got %d", spokes)
		}
		if math.IsNaN(hoodOpen) || math.IsInf(hoodOpen, 0) || hoodOpen < 0 || hoodOpen > 1 {
			return clikit.Usagef("-hood-open must be finite in [0, 1], got %v", hoodOpen)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshcatapult.MeshCarriageOptions{
			Preset:           preset,
			Length:           length,
			Width:            width,
			Height:           height,
			RearWheelRadius:  rearWheelRadius,
			FrontWheelRadius: frontWheelRadius,
			Spokes:           spokes,
			HoodOpen:         hoodOpen,
			Lanterns:         lanterns,
			Segments:         segments,
			Seed:             seed,
			BodyColor:        bodyColor,
			TrimColor:        trimColor,
			SeatColor:        seatColor,
			WoodColor:        woodColor,
			IronColor:        ironColor,
			LightColor:       lightColor,
		}

		rep, err := authormeshcatapult.WriteMeshCarriageGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrgResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshcarriage"},
			MeshCarriageReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, spokes=%d, lanterns=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Spokes, rep.Lanterns, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
