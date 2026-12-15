package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshcarnivalCommand = &command{
	name:    "meshcarnival",
	summary: "Generate procedural carnival booth, ticket kiosk, high-striker, funhouse arch, and midway arcade GLBs",
	define:  mcrvDefine,
}

type mcrvResult struct {
	result
	author.MeshCarnivalReport
}

func mcrvDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshCarnivalOptions()
	var (
		outPath  string
		preset   string
		width    float64
		depth    float64
		height   float64
		bulbs    int
		stripes  int
		bays     int
		segments int
		seed     int64
		stripeA  string
		stripeB  string
		wood     string
		gold     string
		light    string
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "carnival `preset`: booth, ticket, striker, funhouse, or midway")
	fs.Float64Var(&width, "width", defaults.Width, "overall prop `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall prop `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (> 0)")
	fs.IntVar(&bulbs, "bulbs", defaults.Bulbs, "emissive marquee `bulbs` count (0..64)")
	fs.IntVar(&stripes, "stripes", defaults.Stripes, "awning and panel `stripes` count (2..32)")
	fs.IntVar(&bays, "bays", defaults.Bays, "midway arcade `bays` or shelf divisions (1..8)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe and arch `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for prize and prop variation")
	fs.StringVar(&stripeA, "stripe-a", defaults.StripeA, "primary stripe and curtain `color` in #RRGGBB hex")
	fs.StringVar(&stripeB, "stripe-b", defaults.StripeB, "secondary stripe and panel `color` in #RRGGBB hex")
	fs.StringVar(&wood, "wood", defaults.Wood, "painted timber booth and counter `color` in #RRGGBB hex")
	fs.StringVar(&gold, "gold", defaults.Gold, "brass bell, finial, and trim `color` in #RRGGBB hex")
	fs.StringVar(&light, "light", defaults.Light, "emissive marquee bulb and neon sign `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshcarnival takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshcarnival needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "booth", "ticket", "striker", "funhouse", "midway":
		default:
			return usagef("-preset must be booth, ticket, striker, funhouse, or midway, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if bulbs < 0 || bulbs > 64 {
			return usagef("-bulbs must be in [0, 64], got %d", bulbs)
		}
		if stripes < 2 || stripes > 32 {
			return usagef("-stripes must be in [2, 32], got %d", stripes)
		}
		if bays < 1 || bays > 8 {
			return usagef("-bays must be in [1, 8], got %d", bays)
		}
		if segments < 6 || segments > 48 {
			return usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := author.MeshCarnivalOptions{
			Preset:   preset,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Bulbs:    bulbs,
			Stripes:  stripes,
			Bays:     bays,
			Segments: segments,
			Seed:     seed,
			StripeA:  stripeA,
			StripeB:  stripeB,
			Wood:     wood,
			Gold:     gold,
			Light:    light,
		}

		rep, err := author.WriteMeshCarnivalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrvResult{
			result:             result{Version: jsonVersion, Command: "meshcarnival"},
			MeshCarnivalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, bulbs=%d, stripes=%d, bays=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Bulbs, rep.Stripes, rep.Bays, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
