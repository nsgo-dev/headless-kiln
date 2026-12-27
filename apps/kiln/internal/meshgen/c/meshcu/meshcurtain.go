package meshcu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcurtainCommand = &clikit.Command{
	Name:    "meshcurtain",
	Summary: "Generate pleated drapes, tieback velvet curtains, theater stage curtains, Venetian blinds, and sheer curtains",
	Define:  mctnDefine,
}

type mctnResult struct {
	clikit.Result
	authormeshdam.MeshCurtainReport
}

func mctnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCurtainOptions()
	var (
		outPath    string
		style      string
		width      float64
		height     float64
		openFrac   float64
		folds      int
		rod        bool
		wind       float64
		clothColor string
		rodColor   string
		trimColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "curtain `style`: drapes, tieback, stage, blinds, or sheer; kiln gen mesh stagecurtain is the full version of stage")
	fs.Float64Var(&width, "width", defaults.Width, "window opening `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "curtain drop `height` in meters (> 0)")
	fs.Float64Var(&openFrac, "open", defaults.Open, "curtain parting or slat tilt `fraction` in [0, 1]")
	fs.IntVar(&folds, "folds", defaults.Folds, "vertical cloth `pleats` per panel (3..16)")
	fs.BoolVar(&rod, "rod", defaults.Rod, "include top curtain rod, wall brackets, and finial endcaps")
	fs.Float64Var(&wind, "wind", defaults.Wind, "outward cloth breeze billow `strength` in [0, 1]")
	fs.StringVar(&clothColor, "cloth-color", defaults.ClothColor, "cloth or slat material `color` in #RRGGBB hex")
	fs.StringVar(&rodColor, "rod-color", defaults.RodColor, "rod and hardware material `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "finial, tieback, and trim material `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic pleat variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh curtain takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh curtain needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "drapes", "tieback", "stage", "blinds", "sheer":
		default:
			return clikit.Usagef("-style must be drapes, tieback, stage, blinds, or sheer, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > 1 {
			return clikit.Usagef("-open must be in [0, 1], got %v", openFrac)
		}
		if folds < 3 || folds > 16 {
			return clikit.Usagef("-folds must be in [3, 16], got %d", folds)
		}
		if math.IsNaN(wind) || math.IsInf(wind, 0) || wind < 0 || wind > 1 {
			return clikit.Usagef("-wind must be in [0, 1], got %v", wind)
		}

		opts := authormeshdam.MeshCurtainOptions{
			Style:      style,
			Width:      width,
			Height:     height,
			Open:       openFrac,
			Folds:      folds,
			Rod:        rod,
			Wind:       wind,
			ClothColor: clothColor,
			RodColor:   rodColor,
			TrimColor:  trimColor,
			Seed:       seed,
		}

		rep, err := authormeshdam.WriteMeshCurtainGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctnResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshcurtain"},
			MeshCurtainReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.2f, folds=%d, rod=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Open, rep.Folds, rep.Rod, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
