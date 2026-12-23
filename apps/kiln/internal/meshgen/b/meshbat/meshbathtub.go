package meshbat

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbathtubCommand = &clikit.Command{
	Name:    "meshbathtub",
	Summary: "Generate procedural Victorian clawfoot, Japanese hinoki ofuro, modern freestanding, medieval wooden stave, and Roman marble bathtub GLBs",
	Define:  mbtbDefine,
}

type mbtbResult struct {
	clikit.Result
	authormeshbathtub.MeshBathtubReport
}

func mbtbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBathtubOptions()
	var (
		outPath    string
		style      string
		length     float64
		width      float64
		height     float64
		water      bool
		faucet     bool
		tubColor   string
		metalColor string
		waterColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bathtub `style`: clawfoot, hinoki, modern, wooden, or roman")
	fs.Float64Var(&length, "length", defaults.Length, "outer tub `length` along X in meters (0.60..4.0)")
	fs.Float64Var(&width, "width", defaults.Width, "outer tub `width` along Z in meters (0.45..3.0)")
	fs.Float64Var(&height, "height", defaults.Height, "tub rim `height` along Y in meters (0.30..2.0)")
	fs.BoolVar(&water, "water", defaults.Water, "fill the tub interior with a glossy translucent bathwater surface")
	fs.BoolVar(&faucet, "faucet", defaults.Faucet, "include metallic faucet spout and valve handles")
	fs.StringVar(&tubColor, "tub-color", "", "tub body base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", "", "faucet, feet, hoops, and drain metal `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&waterColor, "water-color", "", "bathwater surface `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bathtub takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bathtub needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "clawfoot", "hinoki", "modern", "wooden", "roman":
		default:
			return clikit.Usagef("-style must be clawfoot, hinoki, modern, wooden, or roman, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.60 || length > 4.0 {
			return clikit.Usagef("-length must be finite and in [0.60, 4.0], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.45 || width > 3.0 {
			return clikit.Usagef("-width must be finite and in [0.45, 3.0], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.30 || height > 2.0 {
			return clikit.Usagef("-height must be finite and in [0.30, 2.0], got %v", height)
		}

		opts := authormeshbathtub.MeshBathtubOptions{
			Style:      style,
			Length:     length,
			Width:      width,
			Height:     height,
			Water:      water,
			Faucet:     faucet,
			TubColor:   tubColor,
			MetalColor: metalColor,
			WaterColor: waterColor,
		}

		rep, err := authormeshbathtub.WriteMeshBathtubGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbtbResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshbathtub"},
			MeshBathtubReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, water=%v, faucet=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Water, rep.Faucet, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
