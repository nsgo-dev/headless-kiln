package meshci

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcircusCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcircus",
	Summary: "Generate procedural circus tent and pavilion GLB landmarks (bigtop, twinpole, royal, haunted, bazaar), and a big top with a lit entrance arch, a tournament pavilion and a sideshow tent",
	Define:  mcrcDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"bigtop-arch", "bigtop"}, {"pavilion", "pavilion"}, {"sideshow", "sideshow"}},
	Command: mcctCommand,
})

type mcrcResult struct {
	clikit.Result
	authormeshdam.MeshCircusReport
}

func mcrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCircusOptions()
	var (
		outPath      string
		preset       string
		radius       float64
		wallHeight   float64
		peakHeight   float64
		stripes      int
		poles        int
		guyRopes     bool
		segments     int
		seed         int64
		stripeAColor string
		stripeBColor string
		poleColor    string
		ropeColor    string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "tent `style`: bigtop, twinpole, royal, haunted, or bazaar; kiln gen kit circus makes the ring, props and ground around one")
	fs.Float64Var(&radius, "radius", defaults.Radius, "tent base `radius` in meters (> 0)")
	fs.Float64Var(&wallHeight, "wall-height", defaults.WallHeight, "side wall eave `height` in meters (> 0)")
	fs.Float64Var(&peakHeight, "peak-height", defaults.PeakHeight, "roof peak `height` in meters (> wall-height)")
	fs.IntVar(&stripes, "stripes", defaults.Stripes, "alternating fabric `stripes` around perimeter (4..64)")
	fs.IntVar(&poles, "poles", defaults.Poles, "perimeter support `poles` count (4..32)")
	fs.BoolVar(&guyRopes, "guy-ropes", defaults.GuyRopes, "add perimeter guy-ropes and ground stakes")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and roof curve `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for flag, lantern, and lean variation")
	fs.StringVar(&stripeAColor, "stripe-a-color", "", "primary canvas stripe `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&stripeBColor, "stripe-b-color", "", "secondary canvas stripe `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&poleColor, "pole-color", "", "timber or metal pole and stake `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&ropeColor, "rope-color", "", "guy-rope, braid, and hardware `color` in #RRGGBB hex (default per style)")
	fs.StringVar(&lightColor, "light-color", "", "emissive carnival bulb or lantern `color` in #RRGGBB hex (default per style)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh circus takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh circus needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bigtop", "twinpole", "royal", "haunted", "bazaar":
		default:
			return clikit.Usagef("-style must be bigtop, twinpole, royal, haunted, or bazaar, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(wallHeight) || math.IsInf(wallHeight, 0) || wallHeight <= 0 {
			return clikit.Usagef("-wall-height must be finite and > 0, got %v", wallHeight)
		}
		if math.IsNaN(peakHeight) || math.IsInf(peakHeight, 0) || peakHeight <= wallHeight {
			return clikit.Usagef("-peak-height must be finite and > -wall-height (%v), got %v", wallHeight, peakHeight)
		}
		if stripes < 4 || stripes > 64 {
			return clikit.Usagef("-stripes must be in [4, 64], got %d", stripes)
		}
		if poles < 4 || poles > 32 {
			return clikit.Usagef("-poles must be in [4, 32], got %d", poles)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshdam.MeshCircusOptions{
			Preset:       preset,
			Radius:       radius,
			WallHeight:   wallHeight,
			PeakHeight:   peakHeight,
			Stripes:      stripes,
			Poles:        poles,
			GuyRopes:     guyRopes,
			Segments:     segments,
			Seed:         seed,
			StripeAColor: stripeAColor,
			StripeBColor: stripeBColor,
			PoleColor:    poleColor,
			RopeColor:    ropeColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshdam.WriteMeshCircusGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrcResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcircus"},
			MeshCircusReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, wall=%.2f, peak=%.2f, stripes=%d, poles=%d, guyRopes=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.WallHeight, rep.PeakHeight, rep.Stripes, rep.Poles, rep.GuyRopes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
