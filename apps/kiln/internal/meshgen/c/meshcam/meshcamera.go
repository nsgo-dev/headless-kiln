package meshcam

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcameraCommand = &clikit.Command{
	Name:    "meshcamera",
	Summary: "Generate procedural 35mm SLR, twin-reel cinema, CCTV surveillance, bellows field, and cinema rig camera GLBs",
	Define:  mcamDefine,
}

type mcamResult struct {
	clikit.Result
	authormeshcatapult.MeshCameraReport
}

func mcamDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCameraOptions()
	var (
		outPath      string
		preset       string
		scale        float64
		lensLength   float64
		lensRadius   float64
		tripod       bool
		tiltAngle    float64
		segments     int
		seed         int64
		bodyColor    string
		leatherColor string
		chromeColor  string
		glassColor   string
		ledColor     string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "camera `style`: slr, cinema, cctv, bellows, or rig; kiln gen mesh securitycam is the full version of cctv")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform `scale` multiplier (> 0)")
	fs.Float64Var(&lensLength, "lens-length", defaults.LensLength, "lens barrel `length` multiplier (0.3..3.0)")
	fs.Float64Var(&lensRadius, "lens-radius", defaults.LensRadius, "lens barrel `radius` multiplier (0.5..2.0)")
	fs.BoolVar(&tripod, "tripod", false, "mount camera on a 3-leg tripod stand (defaults true for cinema and bellows)")
	fs.Float64Var(&tiltAngle, "tilt", defaults.TiltAngle, "camera head pitch `angle` in degrees (-60..60)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial cylinder and lens `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&bodyColor, "body-color", "", "camera body or wood `color` in #RRGGBB hex; defaults to style palette")
	fs.StringVar(&leatherColor, "leather-color", "", "leatherette, bellows, or grip `color` in #RRGGBB hex; defaults to style palette")
	fs.StringVar(&chromeColor, "chrome-color", "", "chrome, brass, or metal hardware `color` in #RRGGBB hex; defaults to style palette")
	fs.StringVar(&glassColor, "glass-color", "", "optical lens glass `color` in #RRGGBB hex; defaults to style palette")
	fs.StringVar(&ledColor, "led-color", "", "emissive recording/IR LED or monitor `color` in #RRGGBB hex; defaults to style palette")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh camera takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh camera needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "slr", "cinema", "cctv", "bellows", "rig":
		default:
			return clikit.Usagef("-style must be slr, cinema, cctv, bellows, or rig, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(lensLength) || math.IsInf(lensLength, 0) || lensLength < 0.3 || lensLength > 3.0 {
			return clikit.Usagef("-lens-length must be in [0.3, 3.0], got %v", lensLength)
		}
		if math.IsNaN(lensRadius) || math.IsInf(lensRadius, 0) || lensRadius < 0.5 || lensRadius > 2.0 {
			return clikit.Usagef("-lens-radius must be in [0.5, 2.0], got %v", lensRadius)
		}
		if math.IsNaN(tiltAngle) || math.IsInf(tiltAngle, 0) || tiltAngle < -60 || tiltAngle > 60 {
			return clikit.Usagef("-tilt must be in [-60, 60], got %v", tiltAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		tripodSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "tripod" {
				tripodSet = true
			}
		})

		opts := authormeshcatapult.MeshCameraOptions{
			Preset:       preset,
			Scale:        scale,
			LensLength:   lensLength,
			LensRadius:   lensRadius,
			TiltAngle:    tiltAngle,
			Segments:     segments,
			Seed:         seed,
			BodyColor:    bodyColor,
			LeatherColor: leatherColor,
			ChromeColor:  chromeColor,
			GlassColor:   glassColor,
			LEDColor:     ledColor,
		}
		if tripodSet {
			opts.Tripod = &tripod
		}

		rep, err := authormeshcatapult.WriteMeshCameraGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcamResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcamera"},
			MeshCameraReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, tripod=%t, tilt=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Tripod, rep.TiltAngle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
