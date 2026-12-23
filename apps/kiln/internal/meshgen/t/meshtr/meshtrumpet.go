package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtrumpetCommand = &clikit.Command{
	Name:    "meshtrumpet",
	Summary: "Generate procedural brass trumpet, herald fanfare trumpet, cavalry bugle, French horn, and flugelhorn GLBs (jazz, herald, bugle, frenchhorn, flugelhorn)",
	Define:  mtrmDefine,
}

type mtrmResult struct {
	clikit.Result
	authormeshuvcopy.MeshTrumpetReport
}

func mtrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTrumpetOptions()
	var (
		outPath     string
		preset      string
		scale       float64
		length      float64
		bellRadius  float64
		valves      int
		banner      bool
		segments    int
		seed        int64
		brassColor  string
		silverColor string
		pearlColor  string
		bannerColor string
		cordColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "trumpet `preset`: jazz, herald, bugle, frenchhorn, or flugelhorn")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall uniform `scale` multiplier (> 0)")
	fs.Float64Var(&length, "length", defaults.Length, "nominal instrument `length` in meters (> 0)")
	fs.Float64Var(&bellRadius, "bell-radius", defaults.BellRadius, "flared acoustic bell rim `radius` in meters (> 0)")
	fs.IntVar(&valves, "valves", defaults.Valves, "number of piston or rotary `valves` (0..4)")
	fs.BoolVar(&banner, "banner", defaults.Banner, "attach hanging embroidered heraldic banner on herald preset")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial tube and lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware and cloth variation")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "polished golden brass tubing and bell `color` in #RRGGBB hex")
	fs.StringVar(&silverColor, "silver-color", defaults.SilverColor, "silver-plated body, chrome slide, and mouthpiece `color` in #RRGGBB hex")
	fs.StringVar(&pearlColor, "pearl-color", defaults.PearlColor, "mother-of-pearl valve button inlay `color` in #RRGGBB hex")
	fs.StringVar(&bannerColor, "banner-color", defaults.BannerColor, "heraldic cloth banner `color` in #RRGGBB hex")
	fs.StringVar(&cordColor, "cord-color", defaults.CordColor, "braided cavalry bugle cord and tassel `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trumpet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trumpet needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "jazz", "herald", "bugle", "frenchhorn", "flugelhorn":
		default:
			return clikit.Usagef("-preset must be jazz, herald, bugle, frenchhorn, or flugelhorn, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(bellRadius) || math.IsInf(bellRadius, 0) || bellRadius <= 0 {
			return clikit.Usagef("-bell-radius must be finite and > 0, got %v", bellRadius)
		}
		if valves < 0 || valves > 4 {
			return clikit.Usagef("-valves must be in [0, 4], got %d", valves)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTrumpetOptions{
			Preset:      preset,
			Scale:       scale,
			Length:      length,
			BellRadius:  bellRadius,
			Valves:      valves,
			Banner:      banner,
			Segments:    segments,
			Seed:        seed,
			BrassColor:  brassColor,
			SilverColor: silverColor,
			PearlColor:  pearlColor,
			BannerColor: bannerColor,
			CordColor:   cordColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTrumpetGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshtrumpet"},
			MeshTrumpetReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, length=%.2f, bellRadius=%.3f, valves=%d, banner=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Length, rep.BellRadius, rep.Valves, rep.Banner, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
