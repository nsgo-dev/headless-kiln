package meshli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlighthouseCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshlighthouse",
	Summary: "Generate procedural lighthouse landmark GLBs (coastal, stone, harbor, pharos, scifi, glazed coastal, iron skeletal, paneled scifi)",
	Define:  mlthDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"glazed-coastal", "coastal"}, {"skeletal", "skeletal"}, {"paneled-scifi", "scifi"}},
	Command: mlghtCommand,
})

type mlthResult struct {
	clikit.Result
	authormeshlightmap.MeshLighthouseReport
}

func mlthDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLighthouseOptions()
	var (
		outPath       string
		preset        string
		height        float64
		baseRadius    float64
		topRadius     float64
		stripes       int
		galleryRadius float64
		segments      int
		seed          int64
		towerColor    string
		stripeColor   string
		roofColor     string
		lightColor    string
		stoneColor    string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "lighthouse `style`: coastal, stone, harbor, pharos, or scifi; kiln gen kit dock -type lighthouse makes a lighthouse on a waterline foundation, and kiln gen kit lighthouse makes coastal lighthouse kit props")
	fs.Float64Var(&height, "height", defaults.Height, "overall lighthouse `height` in meters (> 0)")
	fs.Float64Var(&baseRadius, "base-radius", defaults.BaseRadius, "tower base `radius` in meters (> 0)")
	fs.Float64Var(&topRadius, "top-radius", defaults.TopRadius, "tower top `radius` in meters (> 0)")
	fs.IntVar(&stripes, "stripes", defaults.Stripes, "alternating horizontal stripe `count` (0..24)")
	fs.Float64Var(&galleryRadius, "gallery-radius", defaults.GalleryRadius, "cantilevered gallery deck `radius` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial tower `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for architectural variation")
	fs.StringVar(&towerColor, "tower-color", defaults.TowerColor, "main tower masonry/metal `color` in #RRGGBB hex")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "stripe and trim band `color` in #RRGGBB hex")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof, cupola, and ironwork `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive beacon and lantern `color` in #RRGGBB hex")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "foundation plinth and stone annex `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lighthouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lighthouse needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "coastal", "stone", "harbor", "pharos", "scifi":
		default:
			return clikit.Usagef("-style must be coastal, stone, harbor, pharos, or scifi, got %q", preset)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(baseRadius) || math.IsInf(baseRadius, 0) || baseRadius <= 0 {
			return clikit.Usagef("-base-radius must be finite and > 0, got %v", baseRadius)
		}
		if math.IsNaN(topRadius) || math.IsInf(topRadius, 0) || topRadius <= 0 {
			return clikit.Usagef("-top-radius must be finite and > 0, got %v", topRadius)
		}
		if math.IsNaN(galleryRadius) || math.IsInf(galleryRadius, 0) || galleryRadius <= 0 {
			return clikit.Usagef("-gallery-radius must be finite and > 0, got %v", galleryRadius)
		}
		if stripes < 0 || stripes > 24 {
			return clikit.Usagef("-stripes must be in [0, 24], got %d", stripes)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshlightmap.MeshLighthouseOptions{
			Preset:        preset,
			Height:        height,
			BaseRadius:    baseRadius,
			TopRadius:     topRadius,
			Stripes:       stripes,
			GalleryRadius: galleryRadius,
			Segments:      segments,
			Seed:          seed,
			TowerColor:    towerColor,
			StripeColor:   stripeColor,
			RoofColor:     roofColor,
			LightColor:    lightColor,
			StoneColor:    stoneColor,
		}

		rep, err := authormeshlightmap.WriteMeshLighthouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlthResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshlighthouse"},
			MeshLighthouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, height=%.2f, stripes=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.Stripes, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
