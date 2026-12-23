package meshsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshscooterCommand = &clikit.Command{
	Name:    "meshscooter",
	Summary: "Generate procedural urban scooter GLBs (vespa, electric, delivery, trike, cyberpunk)",
	Define:  msctScooterDefine,
}

type msctScooterResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshScooterReport
}

func msctScooterDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshScooterOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		steerAngle  float64
		cargoBox    bool
		segments    int
		seed        int64
		paintColor  string
		chromeColor string
		tireColor   string
		seatColor   string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "scooter `preset`: vespa, electric, delivery, trike, or cyberpunk")
	fs.Float64Var(&length, "length", defaults.Length, "overall scooter `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall handlebar/body `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall scooter `height` in meters (> 0)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "wheel outer `radius` in meters (> 0)")
	fs.Float64Var(&steerAngle, "steer-angle", defaults.SteerAngle, "front steering turn `degrees` (-45..45)")
	fs.BoolVar(&cargoBox, "cargo-box", defaults.CargoBox, "mount a painted rear insulated cargo box (always included on delivery preset)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "body fairing/stem `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&chromeColor, "chrome-color", defaults.ChromeColor, "chrome bezel, mirror, rack, and fork `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "matte rubber tire and grip `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "leather saddle seat and trim `color` in #RRGGBB hex (default: preset palette)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive headlamp, LED dash, and rim glow `color` in #RRGGBB hex (default: preset palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh scooter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh scooter needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "vespa", "electric", "delivery", "trike", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be vespa, electric, delivery, trike, or cyberpunk, got %q", preset)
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
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if math.IsNaN(steerAngle) || math.IsInf(steerAngle, 0) || math.Abs(steerAngle) > 45 {
			return clikit.Usagef("-steer-angle must be in [-45, 45], got %v", steerAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshshrinkwrap.MeshScooterOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			SteerAngle:  steerAngle,
			CargoBox:    cargoBox,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			ChromeColor: chromeColor,
			TireColor:   tireColor,
			SeatColor:   seatColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshScooterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msctScooterResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshscooter"},
			MeshScooterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, wheelRadius=%.2f, steerAngle=%.1f, cargoBox=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.WheelRadius, rep.SteerAngle, rep.CargoBox, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
