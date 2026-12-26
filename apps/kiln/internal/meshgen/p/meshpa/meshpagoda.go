package meshpa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpagodaCommand = &clikit.Command{
	Name:    "meshpagoda",
	Summary: "Generate procedural Japanese pagoda, Chinese octagonal tower, castle keep, stone stupa, and belltower GLBs",
	Define:  mpgdDefine,
}

type mpgdResult struct {
	clikit.Result
	authormeshpotion.MeshPagodaReport
}

func mpgdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPagodaOptions()
	var (
		outPath   string
		style     string
		tiers     int
		width     float64
		height    float64
		lit       bool
		wallColor string
		roofColor string
		trimColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "pagoda `style`: japanese, chinese, castle, stone, or belltower; kiln gen kit pagoda makes a tiered pagoda in the same finishes as its lanterns, pavilions, bridges and gardens, with an optional scene")
	fs.IntVar(&tiers, "tiers", 0, "stacked roof `tiers` (2..7; 0 uses style default: 5 japanese/chinese, 3 castle/stone, 2 belltower)")
	fs.Float64Var(&width, "width", 0, "base footprint `width` in meters (0.5..40.0; 0 uses style default: 6.0, or 1.6 for stone)")
	fs.Float64Var(&height, "height", 0, "total spire `height` in meters (1.0..80.0; 0 uses style default: 16.0, or 3.6 for stone)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate warm glowing shoji paper window panels on each tier")
	fs.StringVar(&wallColor, "wall-color", "", "wall/plaster base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof tile base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "pillar/railing/ridge trim `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pagoda takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pagoda needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "japanese", "chinese", "castle", "stone", "belltower":
		default:
			return clikit.Usagef("-style must be japanese, chinese, castle, stone, or belltower, got %q", style)
		}

		var tiersSet, widthSet, heightSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "tiers":
				tiersSet = true
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			}
		})

		if tiersSet && (tiers < 2 || tiers > 7) {
			return clikit.Usagef("-tiers must be in [2, 7], got %d", tiers)
		}
		if widthSet && (math.IsNaN(width) || math.IsInf(width, 0) || width < 0.5 || width > 40.0) {
			return clikit.Usagef("-width must be finite and in [0.5, 40.0], got %v", width)
		}
		if heightSet && (math.IsNaN(height) || math.IsInf(height, 0) || height < 1.0 || height > 80.0) {
			return clikit.Usagef("-height must be finite and in [1.0, 80.0], got %v", height)
		}

		opts := authormeshpotion.MeshPagodaOptions{
			Style:     style,
			Tiers:     tiers,
			Width:     width,
			Height:    height,
			Lit:       lit,
			WallColor: wallColor,
			RoofColor: roofColor,
			TrimColor: trimColor,
		}

		rep, err := authormeshpotion.WriteMeshPagodaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpgdResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshpagoda"},
			MeshPagodaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, tiers=%d, lit=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Tiers, rep.Lit, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
