package meshz

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshzeppelinCommand = &clikit.Command{
	Name:    "meshzeppelin",
	Summary: "Generate procedural rigid zeppelin and dirigible airship GLBs (transatlantic, military, steampunk, cyberpunk, dreadnought)",
	Define:  mzplDefine,
}

type mzplResult struct {
	clikit.Result
	authornormal.MeshZeppelinReport
}

func mzplDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authornormal.DefaultMeshZeppelinOptions()
	var (
		outPath      string
		preset       string
		length       float64
		radius       float64
		finSpan      float64
		engines      int
		ribs         int
		propAngle    float64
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
	fs.StringVar(&preset, "preset", defaults.Preset, "zeppelin `preset`: transatlantic, military, steampunk, cyberpunk, or dreadnought")
	fs.Float64Var(&length, "length", defaults.Length, "overall airship `length` in meters (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "maximum hull `radius` in meters (> 0)")
	fs.Float64Var(&finSpan, "fin-span", defaults.FinSpan, "tail stabilizer `fin span` in meters (> 0)")
	fs.IntVar(&engines, "engines", defaults.Engines, "number of outboard or underslung engine `nacelles` (0..8)")
	fs.IntVar(&ribs, "ribs", defaults.Ribs, "number of structural hull `ribs` (4..48)")
	fs.Float64Var(&propAngle, "prop-angle", defaults.PropAngle, "propeller blade rotation `angle` in degrees")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial hull `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural variation")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "optional dirigible envelope `#RRGGBB` hex color override")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "optional stripe or camouflage `#RRGGBB` hex color override")
	fs.StringVar(&gondolaColor, "gondola-color", defaults.GondolaColor, "optional gondola or superstructure `#RRGGBB` hex color override")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "optional metallic nacelle, propeller, or brass `#RRGGBB` hex color override")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "optional emissive cabin window, searchlight, or holo `#RRGGBB` hex color override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh zeppelin takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh zeppelin needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "transatlantic", "military", "steampunk", "cyberpunk", "dreadnought":
		default:
			return clikit.Usagef("-preset must be transatlantic, military, steampunk, cyberpunk, or dreadnought, got %q", preset)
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
		if engines < 0 || engines > 8 {
			return clikit.Usagef("-engines must be in [0, 8], got %d", engines)
		}
		if ribs < 4 || ribs > 48 {
			return clikit.Usagef("-ribs must be in [4, 48], got %d", ribs)
		}
		if math.IsNaN(propAngle) || math.IsInf(propAngle, 0) {
			return clikit.Usagef("-prop-angle must be finite, got %v", propAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authornormal.MeshZeppelinOptions{
			Preset:       preset,
			Length:       length,
			Radius:       radius,
			FinSpan:      finSpan,
			Engines:      engines,
			Ribs:         ribs,
			PropAngle:    propAngle,
			Segments:     segments,
			Seed:         seed,
			HullColor:    hullColor,
			StripeColor:  stripeColor,
			GondolaColor: gondolaColor,
			MetalColor:   metalColor,
			LightColor:   lightColor,
		}

		rep, err := authornormal.WriteMeshZeppelinGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mzplResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshzeppelin"},
			MeshZeppelinReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, radius=%.2f, engines=%d, ribs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Radius, rep.Engines, rep.Ribs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
