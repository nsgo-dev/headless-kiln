package meshq

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshquadbikeCommand = &clikit.Command{
	Name:    "meshquadbike",
	Summary: "Generate procedural off-road ATV quadbike GLBs (utility, sport, military, amphibious, scifi, ranch, motocross, tactical)",
	Define:  mqdbDefine,
}

type mqdbResult struct {
	clikit.Result
	authormeshrocket.MeshQuadbikeReport
}

func mqdbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshQuadbikeOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		racks       bool
		steerAngle  float64
		segments    int
		seed        int64
		paintColor  string
		frameColor  string
		tireColor   string
		seatColor   string
		lightColor  string
		asJSON      bool
		atv         matvqFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "quadbike `preset`: utility, sport, military, amphibious, or scifi, or ranch, motocross, or tactical for the 4x4 utility quad, motocross sport quad and tactical recon 4-wheeler, which take -lit, steer up to 30 degrees and keep their own proportions unless -width, -length or -height is set")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "outer wheel `radius` in meters (> 0)")
	fs.BoolVar(&racks, "racks", defaults.Racks, "include cargo racks, ammo crate, bed rails, or rear battery pack")
	fs.Float64Var(&steerAngle, "steer-angle", defaults.SteerAngle, "front wheel and handlebar steering `angle` in degrees (-35..35)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels and tubes (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle tread variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "bodywork paint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "chassis and rack frame `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "rubber tire `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", defaults.SeatColor, "saddle seat `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	atv.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh quadbike takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh quadbike needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := matvqStyles[preset]; ok {
			return matvqRun(a, set, matvqArgs{
				preset: preset, width: width, length: length, height: height, steer: steerAngle, seed: seed, out: outPath, asJSON: asJSON, flags: atv,
			})
		}
		switch preset {
		case "utility", "sport", "military", "amphibious", "scifi":
		default:
			return clikit.Usagef("-preset must be utility, sport, military, amphibious, scifi, ranch, motocross, or tactical, got %q", preset)
		}
		for _, name := range matvqOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset ranch, motocross, or tactical only", name)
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
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if math.IsNaN(steerAngle) || math.IsInf(steerAngle, 0) || math.Abs(steerAngle) > 35 {
			return clikit.Usagef("-steer-angle must be in [-35, 35], got %v", steerAngle)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshrocket.MeshQuadbikeOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			Racks:       racks,
			SteerAngle:  steerAngle,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			FrameColor:  frameColor,
			TireColor:   tireColor,
			SeatColor:   seatColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshrocket.WriteMeshQuadbikeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mqdbResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshquadbike"},
			MeshQuadbikeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, wheels=%d, racks=%t, steer=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Wheels, rep.Racks, rep.SteerAngle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
