package cmdsc

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var ScrewCommand = &clikit.Command{
	Name:    "screw",
	Summary: "Generate Blender-style lathe rotational surfaces and helical screw coils from 2D profiles or presets",
	Define:  defineScrew,
}

type screwResult struct {
	clikit.Result
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	authorcrowd.ScrewReport
}

func defineScrew(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		preset        string
		profile       string
		steps         int
		angleDeg      float64
		screwPitch    float64
		iterations    int
		axis          string
		capEnds       bool
		smoothNormals bool
		hardAngleDeg  float64
		colorHex      string
		metallic      float64
		roughness     float64
		scale         float64
		out           string
		asJSON        bool
	)

	fs.StringVar(&preset, "preset", authorcrowd.DefaultScrewPreset,
		fmt.Sprintf("built-in lathe/helical profile `preset` (ignored when -profile is set): %s", strings.Join(authorcrowd.ScrewPresets(), ", ")))
	fs.StringVar(&profile, "profile", "",
		"custom semicolon-separated 2D `r,y` profile points in metres (e.g. \"0.5,0;0.3,0.5;0.4,1.0\"; comma-separated r:y points such as \"0.5:0,0.3:0.5\" also read)")
	fs.IntVar(&steps, "steps", authorcrowd.DefaultScrewSteps,
		fmt.Sprintf("angular segments `N` per turn (clamped %d-%d)", authorcrowd.MinScrewSteps, authorcrowd.MaxScrewSteps))
	fs.Float64Var(&angleDeg, "angle", authorcrowd.DefaultScrewAngleDeg,
		"sweep angle per iteration in `degrees` (non-zero; supports partial arcs like 180 or 270, and a negative angle sweeps the other way round the axis, coiling a helix the other hand)")
	fs.Float64Var(&screwPitch, "screw", authorcrowd.DefaultScrewPitch,
		fmt.Sprintf("axial translation per turn in `metres` for helical coils/threads (defaults to %.2f for spring-coil, 0.14 for spring and 0.08 for bolt-thread)", authorcrowd.DefaultSpringCoilPitch))
	fs.IntVar(&iterations, "iterations", authorcrowd.DefaultScrewIterations,
		fmt.Sprintf("number of revolution `turns` (clamped %d-%d; defaults to %d for spring-coil and spring, 5 for bolt-thread)", authorcrowd.MinScrewIterations, authorcrowd.MaxScrewIterations, authorcrowd.DefaultSpringCoilIterations))
	fs.StringVar(&axis, "axis", authorcrowd.DefaultScrewAxis,
		"revolution `axis`: y, x, or z")
	fs.BoolVar(&capEnds, "cap-ends", true,
		"cap open top/bottom rings at r > 0 and partial-angle or helical end faces")
	fs.BoolVar(&smoothNormals, "smooth-normals", true,
		"smooth radial and profile normals with crease preservation at sharp profile corners")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authorcrowd.DefaultScrewHardAngleDeg,
		"profile corner crease angle threshold in `degrees` (0-180) when -smooth-normals is enabled")
	fs.StringVar(&colorHex, "color", "",
		"optional sRGB hex material tint `#RRGGBB` overriding the preset material colour")
	fs.Float64Var(&metallic, "metallic", 0,
		"optional PBR metallic factor `f` in [0, 1] overriding the preset material")
	fs.Float64Var(&roughness, "roughness", 0,
		"optional PBR roughness factor `f` in [0, 1] overriding the preset material")
	fs.Float64Var(&scale, "scale", 1,
		"uniform size `multiplier` (> 0) applied to the profile and the -screw pitch")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("screw takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("screw needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg == 0 {
			return clikit.Usagef("-angle must be finite and non-zero, got %v", angleDeg)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0, got %v", scale)
		}
		if math.IsNaN(screwPitch) || math.IsInf(screwPitch, 0) {
			return clikit.Usagef("-screw must be finite, got %v", screwPitch)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return clikit.Usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		if setFlags["metallic"] && (math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1) {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if setFlags["roughness"] && (math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1) {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if setFlags["color"] && colorHex != "" {
			if _, err := authorcrowd.ParseScrewColor(colorHex); err != nil {
				return clikit.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
			}
		}

		iterVal := iterations
		if !setFlags["iterations"] {
			iterVal = 0
		}
		opts := authorcrowd.ScrewOptions{
			Preset:           preset,
			Profile:          profile,
			Steps:            steps,
			AngleDeg:         angleDeg,
			ScrewPitch:       screwPitch,
			ScrewPitchSet:    setFlags["screw"],
			Iterations:       iterVal,
			IterationsSet:    setFlags["iterations"],
			Axis:             axis,
			CapEnds:          capEnds,
			CapEndsSet:       true,
			SmoothNormals:    smoothNormals,
			SmoothNormalsSet: true,
			HardAngleDeg:     hardAngleDeg,
			HardAngleSet:     true,
			Color:            colorHex,
			Metallic:         metallic,
			MetallicSet:      setFlags["metallic"],
			Roughness:        roughness,
			RoughnessSet:     setFlags["roughness"],
			Scale:            scale,
		}

		built, rep, err := authorcrowd.GenerateScrew(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := screwResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "screw",
				Diagnostics: []diag.Diagnostic{},
			},
			File:        out,
			Bytes:       len(glbBytes),
			ScrewReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s screw mesh (%d pts, %d steps, %.1f deg, pitch %.2fm, %d turns, axis %s, %d verts, %d tris) -> %s (%d bytes)\n",
				rep.Preset, rep.ProfilePoints, rep.Steps, rep.AngleDeg, rep.ScrewPitch, rep.Iterations, rep.Axis, rep.Vertices, rep.Triangles, out, len(glbBytes))
		})
	}
}
