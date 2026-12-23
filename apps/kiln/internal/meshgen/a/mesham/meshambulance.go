package mesham

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshambulanceCommand = &clikit.Command{
	Name:    "meshambulance",
	Summary: "Generate procedural emergency ambulance GLBs (box, van, military, vintage, cyberpunk, modular, euro, field)",
	Define:  mambDefine,
}

type mambResult struct {
	clikit.Result
	authormeshbathtub.MeshAmbulanceReport
}

func mambDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshAmbulanceOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		doorOpen    float64
		wheelRadius float64
		segments    int
		seed        int64
		paintColor  string
		stripeColor string
		crossColor  string
		tireColor   string
		lightColor  string
		asJSON      bool
		van         mambvFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "ambulance `preset`: box, van, military, vintage, or cyberpunk, or modular, euro, or field for the detailed modular box EMS ambulance, European high-roof paramedic van and 4x4 military field ambulance, which take -open and -lit and default to 2.35 x 6.40 x 2.85 m")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "rear door or ramp open `fraction` in [0, 1]")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "wheel or thruster `radius` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, beacons, and thrusters (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "body paint PBR base `color` in #RRGGBB hex")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "accent stripe or panel PBR base `color` in #RRGGBB hex")
	fs.StringVar(&crossColor, "cross-color", defaults.CrossColor, "medical cross emblem PBR base `color` in #RRGGBB hex")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "rubber tire and underbody PBR base `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emergency lightbar and strobe emissive `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	van.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ambulance takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ambulance needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if slices.Contains(mambvStyles, preset) {
			return mambvRun(a, set, mambvArgs{
				style: preset, width: width, length: length, height: height, seed: seed, out: outPath, asJSON: asJSON, flags: van,
			})
		}
		switch preset {
		case "box", "van", "military", "vintage", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be box, van, military, vintage, cyberpunk, modular, euro, or field, got %q", preset)
		}
		for _, name := range mambvOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset modular, euro, or field only", name)
			}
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
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be in [0, 1], got %v", doorOpen)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshbathtub.MeshAmbulanceOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			DoorOpen:    doorOpen,
			WheelRadius: wheelRadius,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			StripeColor: stripeColor,
			CrossColor:  crossColor,
			TireColor:   tireColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshbathtub.WriteMeshAmbulanceGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mambResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshambulance"},
			MeshAmbulanceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, door-open=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.DoorOpen, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
