package meshbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbeaconCommand = &clikit.Command{
	Name:    "meshbeacon",
	Summary: "Generate procedural sci-fi, radio, buoy, pylon, and signal-fire beacon GLBs that mark an objective, with a light pillar above it on demand",
	Define:  mbcnDefine,
}

type mbcnResult struct {
	clikit.Result
	authorseamrepair.MeshBeaconReport
}

func mbcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBeaconOptions()
	var (
		outPath   string
		style     string
		height    float64
		radius    float64
		active    bool
		beam      bool
		bodyColor string
		trimColor string
		glowColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "beacon `style`: scifi, radio, buoy, pylon, or signal; kiln gen mesh radiotower is the full version of radio, kiln gen mesh buoy of buoy, kiln gen mesh bonfire of signal and kiln gen mesh pylonscifi of pylon")
	fs.Float64Var(&height, "height", defaults.Height, "overall beacon `height` in meters (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base footprint `radius` in meters (> 0)")
	fs.BoolVar(&active, "active", defaults.Active, "illuminate the emissive beacon core, lantern, or signal fire")
	fs.BoolVar(&beam, "beam", defaults.Beam, "add a translucent emissive vertical sky-marker light pillar above the beacon")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "primary hull/structure `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "secondary frame/trim `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive beacon/beam `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh beacon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh beacon needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "scifi", "radio", "buoy", "pylon", "signal":
		default:
			return clikit.Usagef("-style must be scifi, radio, buoy, pylon, or signal, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}

		opts := authorseamrepair.MeshBeaconOptions{
			Style:     style,
			Height:    height,
			Radius:    radius,
			Active:    active,
			Beam:      beam,
			BodyColor: bodyColor,
			TrimColor: trimColor,
			GlowColor: glowColor,
			Seed:      seed,
		}

		rep, err := authorseamrepair.WriteMeshBeaconGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbcnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshbeacon"},
			MeshBeaconReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2f, radius=%.2f, active=%t, beam=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Active, rep.Beam, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
