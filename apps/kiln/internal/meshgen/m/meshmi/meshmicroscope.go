package meshmi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmicroscopeCommand = &clikit.Command{
	Name:    "meshmicroscope",
	Summary: "Generate procedural multi-material laboratory microscope GLBs (lab, antique, stereo, electron, scifi)",
	Define:  mmcrDefine,
}

type mmcrResult struct {
	clikit.Result
	authormeshobservatory.MeshMicroscopeReport
}

func mmcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMicroscopeOptions()
	var (
		outPath    string
		preset     string
		scale      float64
		height     float64
		objectives int
		armAngle   float64
		slide      bool
		segments   int
		seed       int64
		bodyColor  string
		metalColor string
		stageColor string
		glassColor string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", string(defaults.Preset), "microscope `preset`: lab, antique, stereo, electron, or scifi")
	fs.Float64Var(&scale, "scale", defaults.Scale, "uniform scale `factor` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "base prop `height` in meters before -scale (0 = preset default)")
	fs.IntVar(&objectives, "objectives", defaults.Objectives, "number of objective barrels on turret/array (0 = preset default; otherwise 1..6)")
	fs.Float64Var(&armAngle, "arm-angle", defaults.ArmAngle, "stand arm / viewing head tilt `angle` in degrees (-35..35)")
	fs.BoolVar(&slide, "slide", defaults.Slide, "include glass specimen slide, cover slip, and spring clips")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe/cylinder `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&bodyColor, "body-color", "", "optional primary frame sRGB `#RRGGBB` color override")
	fs.StringVar(&metalColor, "metal-color", "", "optional chrome/brass barrels and knobs sRGB `#RRGGBB` color override")
	fs.StringVar(&stageColor, "stage-color", "", "optional matte specimen stage and trim sRGB `#RRGGBB` color override")
	fs.StringVar(&glassColor, "glass-color", "", "optional optical lenses and glass slide sRGB `#RRGGBB` color override")
	fs.StringVar(&lightColor, "light-color", "", "optional emissive illuminator, monitor, or hologram sRGB `#RRGGBB` color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh microscope takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh microscope needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "lab", "antique", "stereo", "electron", "scifi":
		default:
			return clikit.Usagef("-preset must be lab, antique, stereo, electron, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0 (0 = preset default), got %v", height)
		}
		if objectives != 0 && (objectives < 1 || objectives > 6) {
			return clikit.Usagef("-objectives must be 0 or in [1, 6], got %d", objectives)
		}
		if math.IsNaN(armAngle) || math.IsInf(armAngle, 0) || armAngle < -35 || armAngle > 35 {
			return clikit.Usagef("-arm-angle must be in [-35, 35], got %v", armAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshobservatory.MeshMicroscopeOptions{
			Preset:     authormeshobservatory.MeshMicroscopePreset(preset),
			Scale:      scale,
			Height:     height,
			Objectives: objectives,
			ArmAngle:   armAngle,
			Slide:      slide,
			Segments:   segments,
			Seed:       seed,
			BodyColor:  bodyColor,
			MetalColor: metalColor,
			StageColor: stageColor,
			GlassColor: glassColor,
			LightColor: lightColor,
		}

		rep, err := authormeshobservatory.WriteMeshMicroscopeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmcrResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshmicroscope"},
			MeshMicroscopeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, height=%.3fm, objectives=%d, slide=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.Objectives, rep.Slide, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
