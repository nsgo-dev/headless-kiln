package meshsk

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshskateboardCommand = &clikit.Command{
	Name:    "meshskateboard",
	Summary: "Generate procedural skateboard, longboard, retro cruiser, electric mountainboard, and hoverboard GLBs",
	Define:  mskbDefine,
}

type mskbResult struct {
	clikit.Result
	authormeshsplit.MeshSkateboardReport
}

func mskbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSkateboardOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		thickness   float64
		kickAngle   float64
		wheelRadius float64
		truckHeight float64
		segments    int
		seed        int64
		deckColor   string
		gripColor   string
		truckColor  string
		wheelColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "board `style`: street, longboard, retro, electric, or hoverboard; kiln gen mesh hoverboard is the full version of hoverboard")
	fs.Float64Var(&length, "length", 0, "deck `length` in meters (0.30..2.50; 0 uses style default)")
	fs.Float64Var(&width, "width", 0, "deck `width` in meters (0.10..0.60; 0 uses style default)")
	fs.Float64Var(&thickness, "thickness", 0, "deck `thickness` in meters (0.005..0.08; 0 uses style default)")
	fs.Float64Var(&kickAngle, "kick-angle", 0, "kicktail `angle` in degrees (0..45; 0 uses style default)")
	fs.Float64Var(&wheelRadius, "wheel-radius", 0, "wheel `radius` in meters (0.012..0.15; 0 uses style default)")
	fs.Float64Var(&truckHeight, "truck-height", 0, "truck or thruster `height` in meters (0.02..0.20; 0 uses style default)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve tessellation `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware detail variation")
	fs.StringVar(&deckColor, "deck-color", "", "deck underside/body `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&gripColor, "grip-color", "", "griptape or footpad `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&truckColor, "truck-color", "", "truck, hardware, or thruster housing `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&wheelColor, "wheel-color", "", "wheel urethane, tire, or repulsor glow `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", "", "bushing, stripe, motor, or neon trim `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh skateboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh skateboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "street", "longboard", "retro", "electric", "hoverboard":
		default:
			return clikit.Usagef("-style must be street, longboard, retro, electric, or hoverboard, got %q", preset)
		}

		var lengthSet, widthSet, thicknessSet, kickSet, wheelSet, truckSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "length":
				lengthSet = true
			case "width":
				widthSet = true
			case "thickness":
				thicknessSet = true
			case "kick-angle":
				kickSet = true
			case "wheel-radius":
				wheelSet = true
			case "truck-height":
				truckSet = true
			}
		})

		if lengthSet && (math.IsNaN(length) || math.IsInf(length, 0) || length < 0.30 || length > 2.50) {
			return clikit.Usagef("-length must be finite and in [0.30, 2.50], got %v", length)
		}
		if widthSet && (math.IsNaN(width) || math.IsInf(width, 0) || width < 0.10 || width > 0.60) {
			return clikit.Usagef("-width must be finite and in [0.10, 0.60], got %v", width)
		}
		if thicknessSet && (math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness < 0.005 || thickness > 0.08) {
			return clikit.Usagef("-thickness must be finite and in [0.005, 0.08], got %v", thickness)
		}
		if kickSet && (math.IsNaN(kickAngle) || math.IsInf(kickAngle, 0) || kickAngle < 0 || kickAngle > 45) {
			return clikit.Usagef("-kick-angle must be finite and in [0, 45], got %v", kickAngle)
		}
		if wheelSet && (math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius < 0.012 || wheelRadius > 0.15) {
			return clikit.Usagef("-wheel-radius must be finite and in [0.012, 0.15], got %v", wheelRadius)
		}
		if truckSet && (math.IsNaN(truckHeight) || math.IsInf(truckHeight, 0) || truckHeight < 0.02 || truckHeight > 0.20) {
			return clikit.Usagef("-truck-height must be finite and in [0.02, 0.20], got %v", truckHeight)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshsplit.MeshSkateboardOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Thickness:   thickness,
			KickAngle:   kickAngle,
			WheelRadius: wheelRadius,
			TruckHeight: truckHeight,
			Segments:    segments,
			Seed:        seed,
			DeckColor:   deckColor,
			GripColor:   gripColor,
			TruckColor:  truckColor,
			WheelColor:  wheelColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshsplit.WriteMeshSkateboardGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mskbResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshskateboard"},
			MeshSkateboardReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
