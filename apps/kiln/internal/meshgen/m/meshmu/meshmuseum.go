package meshmu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshobservatory"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshmuseumCommand = &clikit.Command{
	Name:    "meshmuseum",
	Summary: "Generate procedural museum building and gallery interior GLBs (pyramid, classical, spiral, victorian, gallery)",
	Define:  mmsmDefine,
}

type mmsmResult struct {
	clikit.Result
	authormeshobservatory.MeshMuseumReport
}

func mmsmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshobservatory.DefaultMeshMuseumOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		columns     int
		banners     int
		pedestals   int
		segments    int
		seed        int64
		stoneColor  string
		glassColor  string
		metalColor  string
		bannerColor string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "museum `preset`: pyramid, classical, spiral, victorian, or gallery")
	fs.Float64Var(&length, "length", defaults.Length, "overall footprint `length` along X in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall footprint `width` along Z in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` along Y in meters (> 0)")
	fs.IntVar(&columns, "columns", defaults.Columns, "portico column or structural bay `count` (2..24)")
	fs.IntVar(&banners, "banners", defaults.Banners, "hanging exhibition banner or wall-art `count` (0..16)")
	fs.IntVar(&pedestals, "pedestals", defaults.Pedestals, "artifact display or courtyard sculpture pedestal `count` (0..16)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial curve `segments` for domes, spirals, and columns (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for artifact and ornament variation")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "stone, marble, concrete, or terracotta wall `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "glazed pyramid, skylight, pool, and vitrine glass `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "structural steel, bronze mullion, dome, and frame `color` in #RRGGBB hex")
	fs.StringVar(&bannerColor, "banner-color", defaults.BannerColor, "exhibition banner, velvet rope, and canvas `color` in #RRGGBB hex")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "gilded ornament, artifact, and gallery spotlight `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh museum takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh museum needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "pyramid", "classical", "spiral", "victorian", "gallery":
		default:
			return clikit.Usagef("-preset must be pyramid, classical, spiral, victorian, or gallery, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if columns < 2 || columns > 24 {
			return clikit.Usagef("-columns must be in [2, 24], got %d", columns)
		}
		if banners < 0 || banners > 16 {
			return clikit.Usagef("-banners must be in [0, 16], got %d", banners)
		}
		if pedestals < 0 || pedestals > 16 {
			return clikit.Usagef("-pedestals must be in [0, 16], got %d", pedestals)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshobservatory.MeshMuseumOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			Columns:     columns,
			Banners:     banners,
			Pedestals:   pedestals,
			Segments:    segments,
			Seed:        seed,
			StoneColor:  stoneColor,
			GlassColor:  glassColor,
			MetalColor:  metalColor,
			BannerColor: bannerColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshobservatory.WriteMeshMuseumGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmsmResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshmuseum"},
			MeshMuseumReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, columns=%d, banners=%d, pedestals=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Columns, rep.Banners, rep.Pedestals, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
