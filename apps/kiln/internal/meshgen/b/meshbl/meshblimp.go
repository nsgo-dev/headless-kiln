package meshbl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshblimpCommand = &clikit.Command{
	Name:    "meshblimp",
	Summary: "Generate procedural blimp aerial prop GLBs (stadium, patrol, barrage, tour, survey)",
	Define:  mblpDefine,
}

type mblpResult struct {
	clikit.Result
	authorcrowd.MeshBlimpReport
}

func mblpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshBlimpOptions()
	var (
		outPath      string
		preset       string
		length       float64
		radius       float64
		finSpan      float64
		propAngle    float64
		ledSign      bool
		segments     int
		seed         int64
		hullColor    string
		stripeColor  string
		gondolaColor string
		metalColor   string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "blimp `preset`: stadium, patrol, barrage, tour, or survey")
	fs.Float64Var(&length, "length", defaults.Length, "overall envelope `length` in meters (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "maximum envelope `radius` in meters (> 0)")
	fs.Float64Var(&finSpan, "fin-span", defaults.FinSpan, "tail stabilizer fin `span` in meters (> 0)")
	fs.Float64Var(&propAngle, "prop-angle", defaults.PropAngle, "propeller or fan rotation `angle` in degrees")
	fs.BoolVar(&ledSign, "led-sign", defaults.LEDSign, "enable glowing side LED banner and navigation/telemetry beacons")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial envelope `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "envelope fabric `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "livery stripe and tail fin `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&gondolaColor, "gondola-color", defaults.GondolaColor, "gondola and fairing `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "propellers, struts, and hardware `color` in #RRGGBB hex (default per preset)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive LED banner and beacon `color` in #RRGGBB hex (default per preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh blimp takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh blimp needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "stadium", "patrol", "barrage", "tour", "survey":
		default:
			return clikit.Usagef("-preset must be stadium, patrol, barrage, tour, or survey, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(finSpan) || math.IsInf(finSpan, 0) || finSpan <= 0 {
			return clikit.Usagef("-fin-span must be finite and > 0, got %v", finSpan)
		}
		if math.IsNaN(propAngle) || math.IsInf(propAngle, 0) {
			return clikit.Usagef("-prop-angle must be finite, got %v", propAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authorcrowd.MeshBlimpOptions{
			Preset:       preset,
			Length:       length,
			Radius:       radius,
			FinSpan:      finSpan,
			PropAngle:    propAngle,
			LEDSign:      ledSign,
			Segments:     segments,
			Seed:         seed,
			HullColor:    hullColor,
			StripeColor:  stripeColor,
			GondolaColor: gondolaColor,
			MetalColor:   metalColor,
			LightColor:   lightColor,
		}

		rep, err := authorcrowd.WriteMeshBlimpGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblpResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshblimp"},
			MeshBlimpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, radius=%.2f, finSpan=%.2f, ledSign=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Radius, rep.FinSpan, rep.LEDSign, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
