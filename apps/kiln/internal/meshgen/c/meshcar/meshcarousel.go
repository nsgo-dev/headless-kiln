package meshcar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcarouselCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcarousel",
	Summary: "Generate procedural Victorian, Venetian, haunted, playground, and steampunk carousel GLBs, and merry-go-rounds: a playground roundabout, a seated spinner and a mini fairground carousel",
	Define:  mcrsCarDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"roundabout", "classic"}, {"seated-spinner", "seated"}, {"mini-fairground", "fairground"}},
	Command: mmrgdCommand,
})

type mcrsCarResult struct {
	clikit.Result
	authormeshcatapult.MeshCarouselReport
}

func mcrsCarDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCarouselOptions()
	var (
		outPath   string
		preset    string
		radius    float64
		height    float64
		mounts    int
		rings     int
		roofPitch float64
		spinAngle float64
		segments  int
		seed      int64
		canopyA   string
		canopyB   string
		gold      string
		wood      string
		light     string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "carousel `style`: victorian, venetian, haunted, playground, or steampunk")
	fs.Float64Var(&radius, "radius", defaults.Radius, "turntable outer `radius` in meters (0.8..30, style-tuned if omitted)")
	fs.Float64Var(&height, "height", defaults.Height, "overall carousel `height` in meters (0.5..40, style-tuned if omitted)")
	fs.IntVar(&mounts, "mounts", defaults.Mounts, "mounts per ring `count` (2..32, style-tuned if omitted)")
	fs.IntVar(&rings, "rings", defaults.Rings, "concentric mount `rings` (1..3, style-tuned if omitted)")
	fs.Float64Var(&roofPitch, "roof-pitch", defaults.RoofPitch, "canopy roof `pitch` ratio (0.05..1.5, style-tuned if omitted)")
	fs.Float64Var(&spinAngle, "spin-angle", defaults.SpinAngle, "turntable rotation `degrees`")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` (12..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&canopyA, "canopy-a", "", "primary canopy stripe `color` in #RRGGBB hex (style default if omitted)")
	fs.StringVar(&canopyB, "canopy-b", "", "secondary canopy stripe `color` in #RRGGBB hex (style default if omitted)")
	fs.StringVar(&gold, "gold", "", "brass hardware, poles, and trim `color` in #RRGGBB hex (style default if omitted)")
	fs.StringVar(&wood, "wood", "", "wooden deck and mount `color` in #RRGGBB hex (style default if omitted)")
	fs.StringVar(&light, "light", "", "emissive marquee bulb and lamp `color` in #RRGGBB hex (style default if omitted)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh carousel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh carousel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case authormeshcatapult.CarouselPresetVictorian, authormeshcatapult.CarouselPresetVenetian, authormeshcatapult.CarouselPresetHaunted, authormeshcatapult.CarouselPresetPlayground, authormeshcatapult.CarouselPresetSteampunk:
		default:
			return clikit.Usagef("-style must be victorian, venetian, haunted, playground, or steampunk, got %q", preset)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})

		opts := authormeshcatapult.DefaultMeshCarouselOptionsForPreset(preset)
		if set["radius"] {
			opts.Radius = radius
		}
		if set["height"] {
			opts.Height = height
		}
		if set["mounts"] {
			opts.Mounts = mounts
		}
		if set["rings"] {
			opts.Rings = rings
		}
		if set["roof-pitch"] {
			opts.RoofPitch = roofPitch
		}
		if set["spin-angle"] {
			opts.SpinAngle = spinAngle
		}
		if set["segments"] {
			opts.Segments = segments
		}
		if set["seed"] {
			opts.Seed = seed
		}
		if set["canopy-a"] {
			opts.CanopyA = canopyA
		}
		if set["canopy-b"] {
			opts.CanopyB = canopyB
		}
		if set["gold"] {
			opts.Gold = gold
		}
		if set["wood"] {
			opts.Wood = wood
		}
		if set["light"] {
			opts.Light = light
		}

		if math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) || opts.Radius < 0.8 || opts.Radius > 30.0 {
			return clikit.Usagef("-radius must be in [0.8, 30.0], got %v", opts.Radius)
		}
		if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0.5 || opts.Height > 40.0 {
			return clikit.Usagef("-height must be in [0.5, 40.0], got %v", opts.Height)
		}
		if opts.Mounts < 2 || opts.Mounts > 32 {
			return clikit.Usagef("-mounts must be in [2, 32], got %d", opts.Mounts)
		}
		if opts.Rings < 1 || opts.Rings > 3 {
			return clikit.Usagef("-rings must be in [1, 3], got %d", opts.Rings)
		}
		if math.IsNaN(opts.RoofPitch) || math.IsInf(opts.RoofPitch, 0) || opts.RoofPitch < 0.05 || opts.RoofPitch > 1.5 {
			return clikit.Usagef("-roof-pitch must be in [0.05, 1.5], got %v", opts.RoofPitch)
		}
		if math.IsNaN(opts.SpinAngle) || math.IsInf(opts.SpinAngle, 0) {
			return clikit.Usagef("-spin-angle must be finite, got %v", opts.SpinAngle)
		}
		if opts.Segments < 12 || opts.Segments > 64 {
			return clikit.Usagef("-segments must be in [12, 64], got %d", opts.Segments)
		}

		rep, err := authormeshcatapult.WriteMeshCarouselGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrsCarResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshcarousel"},
			MeshCarouselReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, height=%.2f, mounts=%d, rings=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Height, rep.Mounts, rep.Rings, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
