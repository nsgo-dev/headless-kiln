package meshsa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsatelliteCommand = &clikit.Command{
	Name:    "meshsatellite",
	Summary: "Generate procedural orbital satellite, space telescope, CubeSat, weather drum, and deep-space relay GLBs (comms, telescope, cubesat, relay, weather)",
	Define:  msatDefine,
}

type msatResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshSatelliteReport
}

func msatDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshSatelliteOptions()
	var (
		outPath     string
		preset      string
		bodyRadius  float64
		bodyLength  float64
		wingSpan    float64
		dishRadius  float64
		segments    int
		seed        int64
		foilColor   string
		metalColor  string
		solarColor  string
		accentColor string
		deployAngle float64
		roughness   float64
		metallic    float64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "satellite `preset`: comms, telescope, cubesat, relay, or weather")
	fs.Float64Var(&bodyRadius, "body-radius", defaults.BodyRadius, "main bus `radius` in meters (> 0)")
	fs.Float64Var(&bodyLength, "body-length", defaults.BodyLength, "main bus `length` in meters (> 0)")
	fs.Float64Var(&wingSpan, "wing-span", defaults.WingSpan, "overall solar wing or radiator `span` in meters (> 0)")
	fs.Float64Var(&dishRadius, "dish-radius", defaults.DishRadius, "primary parabolic dish or sensor `radius` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curvature `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for antenna and hardware variation")
	fs.StringVar(&foilColor, "foil-color", defaults.FoilColor, "gold MLI thermal foil `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "brushed aluminum and structural metal `color` in #RRGGBB hex")
	fs.StringVar(&solarColor, "solar-color", defaults.SolarColor, "photovoltaic solar panel `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "emissive beacon and sensor lens `color` in #RRGGBB hex")
	fs.Float64Var(&deployAngle, "deploy-angle", defaults.DeployAngle, "solar wing or door deployment `angle` in degrees (-90..90)")
	fs.Float64Var(&roughness, "roughness", defaults.Roughness, "base structural metal `roughness` (0.04..1.0)")
	fs.Float64Var(&metallic, "metallic", defaults.Metallic, "base structural metal `metallic` factor (0.0..1.0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh satellite takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh satellite needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "comms", "telescope", "cubesat", "relay", "weather":
		default:
			return clikit.Usagef("-preset must be comms, telescope, cubesat, relay, or weather, got %q", preset)
		}

		if math.IsNaN(bodyRadius) || math.IsInf(bodyRadius, 0) || bodyRadius <= 0 {
			return clikit.Usagef("-body-radius must be finite and > 0, got %v", bodyRadius)
		}
		if math.IsNaN(bodyLength) || math.IsInf(bodyLength, 0) || bodyLength <= 0 {
			return clikit.Usagef("-body-length must be finite and > 0, got %v", bodyLength)
		}
		if math.IsNaN(wingSpan) || math.IsInf(wingSpan, 0) || wingSpan <= 0 {
			return clikit.Usagef("-wing-span must be finite and > 0, got %v", wingSpan)
		}
		if math.IsNaN(dishRadius) || math.IsInf(dishRadius, 0) || dishRadius <= 0 {
			return clikit.Usagef("-dish-radius must be finite and > 0, got %v", dishRadius)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}
		if math.IsNaN(deployAngle) || math.IsInf(deployAngle, 0) || deployAngle < -90 || deployAngle > 90 {
			return clikit.Usagef("-deploy-angle must be in [-90, 90], got %v", deployAngle)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0.04 || roughness > 1.0 {
			return clikit.Usagef("-roughness must be in [0.04, 1.0], got %v", roughness)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0.0 || metallic > 1.0 {
			return clikit.Usagef("-metallic must be in [0.0, 1.0], got %v", metallic)
		}

		opts := authormeshshrinkwrap.MeshSatelliteOptions{
			Preset:      preset,
			BodyRadius:  bodyRadius,
			BodyLength:  bodyLength,
			WingSpan:    wingSpan,
			DishRadius:  dishRadius,
			Segments:    segments,
			Seed:        seed,
			FoilColor:   foilColor,
			MetalColor:  metalColor,
			SolarColor:  solarColor,
			AccentColor: accentColor,
			DeployAngle: deployAngle,
			Roughness:   roughness,
			Metallic:    metallic,
		}

		rep, err := authormeshshrinkwrap.WriteMeshSatelliteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msatResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshsatellite"},
			MeshSatelliteReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, bodyRadius=%.2f, bodyLength=%.2f, wingSpan=%.2f, dishRadius=%.2f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.BodyRadius, rep.BodyLength, rep.WingSpan, rep.DishRadius, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
