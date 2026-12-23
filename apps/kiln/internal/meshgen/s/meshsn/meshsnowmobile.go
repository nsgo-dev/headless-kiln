package meshsn

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsnowmobileCommand = &clikit.Command{
	Name:    "meshsnowmobile",
	Summary: "Generate procedural snowmobile and polar hover-sled GLBs (sport, rescue, military, vintage, scifi)",
	Define:  msnmDefine,
}

type msnmResult struct {
	clikit.Result
	authormeshsplit.MeshSnowmobileReport
}

func msnmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSnowmobileOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		skiLength   float64
		trackLength float64
		steerAngle  float64
		segments    int
		seed        int64
		paintColor  string
		tunnelColor string
		trackColor  string
		seatColor   string
		glassColor  string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "snowmobile `preset`: sport, rescue, military, vintage, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall ski-stance `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&skiLength, "ski-length", defaults.SkiLength, "front steering ski `length` in meters (> 0)")
	fs.Float64Var(&trackLength, "track-length", defaults.TrackLength, "rear caterpillar drive track `length` in meters (> 0)")
	fs.Float64Var(&steerAngle, "steer-angle", defaults.SteerAngle, "front ski and handlebar steering `angle` in degrees (-35..35)")
	fs.IntVar(&segments, "segments", defaults.Segments, "curve and cylinder tessellation `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for micro-detail variation")
	fs.StringVar(&paintColor, "paint-color", "", "nose cowl and body panel `color` in #RRGGBB hex (default from preset)")
	fs.StringVar(&tunnelColor, "tunnel-color", "", "aluminum tunnel, suspension strut, and hardware `color` in #RRGGBB hex (default from preset)")
	fs.StringVar(&trackColor, "track-color", "", "rubber drive track, ski, and grip `color` in #RRGGBB hex (default from preset)")
	fs.StringVar(&seatColor, "seat-color", "", "contoured saddle seat `color` in #RRGGBB hex (default from preset)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted windscreen `color` in #RRGGBB hex (default from preset)")
	fs.StringVar(&lightColor, "light-color", "", "emissive headlight, taillight, beacon, and vent `color` in #RRGGBB hex (default from preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh snowmobile takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh snowmobile needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "sport", "rescue", "military", "vintage", "scifi":
		default:
			return clikit.Usagef("-preset must be sport, rescue, military, vintage, or scifi, got %q", preset)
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
		if math.IsNaN(skiLength) || math.IsInf(skiLength, 0) || skiLength <= 0 {
			return clikit.Usagef("-ski-length must be finite and > 0, got %v", skiLength)
		}
		if math.IsNaN(trackLength) || math.IsInf(trackLength, 0) || trackLength <= 0 {
			return clikit.Usagef("-track-length must be finite and > 0, got %v", trackLength)
		}
		if math.IsNaN(steerAngle) || math.IsInf(steerAngle, 0) || steerAngle < -35 || steerAngle > 35 {
			return clikit.Usagef("-steer-angle must be in [-35, 35], got %v", steerAngle)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshsplit.MeshSnowmobileOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			SkiLength:   skiLength,
			TrackLength: trackLength,
			SteerAngle:  steerAngle,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			TunnelColor: tunnelColor,
			TrackColor:  trackColor,
			SeatColor:   seatColor,
			GlassColor:  glassColor,
			LightColor:  lightColor,
		}

		rep, err := authormeshsplit.WriteMeshSnowmobileGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msnmResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshsnowmobile"},
			MeshSnowmobileReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, steer=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.SteerAngle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
