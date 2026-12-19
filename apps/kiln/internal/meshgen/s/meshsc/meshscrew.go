package meshsc

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshscrewCommand = &clikit.Command{
	Name:    "meshscrew",
	Summary: "Revolve a 2D profile or preset around an axis with optional helical screw pitch into a GLB mesh",
	Define:  mscrDefine,
}

type mscrResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshScrewReport
}

func mscrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshScrewOptions()
	var (
		preset     string
		profile    string
		axisStr    string
		steps      int
		angleDeg   float64
		screw      float64
		iterations int
		capEnds    bool
		scale      float64
		colorHex   string
		metallic   float64
		roughness  float64
		outPath    string
		asJSON     bool
	)

	fs.StringVar(&preset, "preset", defaults.Preset,
		fmt.Sprintf("built-in lathe/helical profile `preset` (ignored when -profile is set): %s", strings.Join(authormeshshrinkwrap.MeshScrewPresets(), ", ")))
	fs.StringVar(&profile, "profile", "",
		"custom comma-separated 2D `r:y` profile points in meters (e.g. \"0.5:0,0.2:0.5,0.4:1.0\")")
	fs.StringVar(&axisStr, "axis", defaults.Axis,
		"revolution `axis`: x, y, or z (case-insensitive)")
	fs.IntVar(&steps, "steps", defaults.Steps,
		"angular segments `N` per iteration (3..256)")
	fs.Float64Var(&angleDeg, "angle", defaults.AngleDeg,
		"angular sweep per iteration in `degrees` (-360..360, non-zero)")
	fs.Float64Var(&screw, "screw", defaults.Screw,
		"axial helical advance per full iteration in `meters` (defaults to 0.14 for spring, 0.08 for bolt-thread)")
	fs.IntVar(&iterations, "iterations", 1,
		"number of stacked helical `turns` (1..32; defaults to 4 for spring, 5 for bolt-thread)")
	fs.BoolVar(&capEnds, "cap-ends", defaults.CapEnds,
		"close open top and bottom circular caps when -screw is 0 and |-angle| is 360")
	fs.Float64Var(&scale, "scale", defaults.Scale,
		"uniform output size `multiplier` (> 0)")
	fs.StringVar(&colorHex, "color", defaults.Color,
		"base PBR material hex `color` (#RRGGBB)")
	fs.Float64Var(&metallic, "metallic", defaults.Metallic,
		"PBR metallic `factor` in [0, 1]")
	fs.Float64Var(&roughness, "roughness", defaults.Roughness,
		"PBR roughness `factor` in [0, 1]")
	fs.StringVar(&outPath, "o", "",
		"output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("meshscrew takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshscrew needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}
		axis, err := authormeshshrinkwrap.ParseMeshScrewAxis(axisStr)
		if err != nil {
			return clikit.Usagef("-axis: %v", err)
		}
		if steps < 3 || steps > 256 {
			return clikit.Usagef("-steps must be in [3, 256], got %d", steps)
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg == 0 || angleDeg < -360 || angleDeg > 360 {
			return clikit.Usagef("-angle must be non-zero and in [-360, 360], got %v", angleDeg)
		}
		if math.IsNaN(screw) || math.IsInf(screw, 0) {
			return clikit.Usagef("-screw must be finite, got %v", screw)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if _, err := authormeshshrinkwrap.ParseMeshScrewColor(colorHex); err != nil {
			return clikit.Usagef("-color: %v", err)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		iterVal := 0
		if setFlags["iterations"] {
			if iterations < 1 || iterations > 32 {
				return clikit.Usagef("-iterations must be in [1, 32], got %d", iterations)
			}
			iterVal = iterations
		}

		opts := authormeshshrinkwrap.MeshScrewOptions{
			Preset:        preset,
			Profile:       profile,
			Axis:          axis,
			Steps:         steps,
			AngleDeg:      angleDeg,
			Screw:         screw,
			ScrewExplicit: setFlags["screw"],
			Iterations:    iterVal,
			CapEnds:       capEnds,
			Scale:         scale,
			Color:         colorHex,
			Metallic:      metallic,
			Roughness:     roughness,
		}

		rep, err := authormeshshrinkwrap.ScrewMeshGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mscrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshscrew"},
			MeshScrewReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, axis=%s, steps=%d, iter=%d, angle=%.4g, screw=%.4g, %d verts, %d tris)\n",
				rep.Output, rep.Preset, rep.Axis, rep.Steps, rep.Iterations,
				rep.AngleDeg, rep.Screw, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
