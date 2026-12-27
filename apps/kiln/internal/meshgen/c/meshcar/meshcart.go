package meshcar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcartCommand = &clikit.Command{
	Name:    "meshcart",
	Summary: "Generate procedural handcart, covered wagon, minecart, wheelbarrow, and flatbed GLBs",
	Define:  mcrtwDefine,
}

type mcrtwResult struct {
	clikit.Result
	authormeshcatapult.MeshCartReport
}

func mcrtwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCartOptions()
	var (
		outPath     string
		style       string
		length      float64
		width       float64
		wheelRadius float64
		spokes      int
		canopy      bool
		woodColor   string
		metalColor  string
		canopyColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "cart `style`: handcart, wagon, minecart, wheelbarrow, or flatbed; kiln gen mesh wagon is the full version of wagon; kiln gen mesh wheelbarrow is the full version of wheelbarrow; kiln gen mesh train -type minecart is the full version of minecart, with a track gauge, a load and axle nodes")
	fs.Float64Var(&length, "length", defaults.Length, "bed `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "bed `width` in meters (> 0)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "wheel `radius` in meters (> 0)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "wheel `spokes` count for spoked-wheel styles (3..32)")
	fs.BoolVar(&canopy, "canopy", defaults.Canopy, "add arched canvas tarp canopy over wagon hoops")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "wood material base `color` in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "metal material base `color` in #RRGGBB hex")
	fs.StringVar(&canopyColor, "canopy-color", defaults.CanopyColor, "canopy material base `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cart needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case authormeshcatapult.MeshCartStyleHandcart,
			authormeshcatapult.MeshCartStyleWagon,
			authormeshcatapult.MeshCartStyleMinecart,
			authormeshcatapult.MeshCartStyleWheelbarrow,
			authormeshcatapult.MeshCartStyleFlatbed:
		default:
			return clikit.Usagef("-style must be handcart, wagon, minecart, wheelbarrow, or flatbed, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if spokes < 3 || spokes > 32 {
			return clikit.Usagef("-spokes must be in [3, 32], got %d", spokes)
		}

		opts := authormeshcatapult.MeshCartOptions{
			Style:       style,
			Length:      length,
			Width:       width,
			WheelRadius: wheelRadius,
			Spokes:      spokes,
			Canopy:      canopy,
			WoodColor:   woodColor,
			MetalColor:  metalColor,
			CanopyColor: canopyColor,
			Seed:        seed,
		}

		rep, err := authormeshcatapult.WriteMeshCartGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrtwResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshcart"},
			MeshCartReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, width=%.2f, wheelRadius=%.2f, spokes=%d, canopy=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Width, rep.WheelRadius, rep.Spokes, rep.Canopy, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
