package meshpr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshprojectorCommand = &clikit.Command{
	Name:    "meshprojector",
	Summary: "Generate procedural cinema, carousel, digital, magic-lantern, and holographic projector GLBs",
	Define:  mprjDefine,
}

type mprjResult struct {
	clikit.Result
	authormeshrocket.MeshProjectorReport
}

func mprjDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshrocket.DefaultMeshProjectorOptions()
	var (
		outPath    string
		preset     string
		scale      float64
		reelRadius float64
		lensLength float64
		beamLength float64
		tiltAngle  float64
		segments   int
		seed       int64
		bodyColor  string
		metalColor string
		reelColor  string
		glassColor string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "projector `style`: cinema, carousel, digital, magiclantern, or holo; kiln gen mesh hologram is the full version of holo")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform scale `factor` (0.05..50)")
	fs.Float64Var(&reelRadius, "reel-radius", defaults.ReelRadius, "film reel or slide tray `radius` in meters (0.04..0.50)")
	fs.Float64Var(&lensLength, "lens-length", defaults.LensLength, "optical lens barrel `length` in meters (0.03..0.60)")
	fs.Float64Var(&beamLength, "beam-length", defaults.BeamLength, "volumetric projection beam `length` in meters (0..5, 0 disables beam)")
	fs.Float64Var(&tiltAngle, "tilt-angle", defaults.TiltAngle, "head pitch tilt `degrees` (-45..45, positive pitches upward)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical optics and reels (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for film fill, slide, and holo variation")
	fs.StringVar(&bodyColor, "body-color", "", "optional housing body sRGB `#RRGGBB` color override")
	fs.StringVar(&metalColor, "metal-color", "", "optional metallic hardware/brass sRGB `#RRGGBB` color override")
	fs.StringVar(&reelColor, "reel-color", "", "optional film reel/tray/fin sRGB `#RRGGBB` color override")
	fs.StringVar(&glassColor, "glass-color", "", "optional optical lens glass sRGB `#RRGGBB` color override")
	fs.StringVar(&lightColor, "light-color", "", "optional emissive lamp and beam sRGB `#RRGGBB` color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh projector takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh projector needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cinema", "carousel", "digital", "magiclantern", "holo":
		default:
			return clikit.Usagef("-style must be cinema, carousel, digital, magiclantern, or holo, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.05 || scale > 50.0 {
			return clikit.Usagef("-scale must be in [0.05, 50], got %v", scale)
		}
		if math.IsNaN(reelRadius) || math.IsInf(reelRadius, 0) || reelRadius < 0.04 || reelRadius > 0.50 {
			return clikit.Usagef("-reel-radius must be in [0.04, 0.50], got %v", reelRadius)
		}
		if math.IsNaN(lensLength) || math.IsInf(lensLength, 0) || lensLength < 0.03 || lensLength > 0.60 {
			return clikit.Usagef("-lens-length must be in [0.03, 0.60], got %v", lensLength)
		}
		if math.IsNaN(beamLength) || math.IsInf(beamLength, 0) || beamLength < 0 || beamLength > 5.0 {
			return clikit.Usagef("-beam-length must be in [0, 5], got %v", beamLength)
		}
		if math.IsNaN(tiltAngle) || math.IsInf(tiltAngle, 0) || tiltAngle < -45.0 || tiltAngle > 45.0 {
			return clikit.Usagef("-tilt-angle must be in [-45, 45], got %v", tiltAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshrocket.MeshProjectorOptions{
			Preset:     preset,
			Scale:      scale,
			ReelRadius: reelRadius,
			LensLength: lensLength,
			BeamLength: beamLength,
			TiltAngle:  tiltAngle,
			Segments:   segments,
			Seed:       seed,
			BodyColor:  bodyColor,
			MetalColor: metalColor,
			ReelColor:  reelColor,
			GlassColor: glassColor,
			LightColor: lightColor,
		}

		rep, err := authormeshrocket.WriteMeshProjectorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mprjResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshprojector"},
			MeshProjectorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, beam=%.2f, tilt=%.1f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.BeamLength, rep.TiltAngle, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
