package meshwa

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshwaterwheelCommand = &clikit.Command{
	Name:    "meshwaterwheel",
	Summary: "Generate procedural medieval overshot, undershot, bamboo noria, steampunk turbine, and paddleboat waterwheel GLBs",
	Define:  mwwlDefine,
}

type mwwlResult struct {
	clikit.Result
	authormeshweld.MeshWaterwheelReport
}

func mwwlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshWaterwheelOptions()
	var (
		outPath    string
		style      string
		radius     float64
		width      float64
		buckets    int
		angle      float64
		stand      bool
		flume      bool
		woodColor  string
		metalColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "waterwheel `style`: overshot, undershot, noria, steampunk, or paddleboat")
	fs.Float64Var(&radius, "radius", defaults.Radius, "outer wheel `radius` in meters (0.4..8.0)")
	fs.Float64Var(&width, "width", defaults.Width, "wheel face `width` in meters (0.15..4.0)")
	fs.IntVar(&buckets, "buckets", defaults.Buckets, "number of `buckets` or paddles around the rim (8..32)")
	fs.Float64Var(&angle, "angle", defaults.Angle, "wheel rotation `angle` in degrees around the Z axle")
	fs.BoolVar(&stand, "stand", defaults.Stand, "add grounded A-frame axle support stand resting on Y=0 (otherwise axle is centered at origin)")
	fs.BoolVar(&flume, "flume", defaults.Flume, "add overhead wooden/iron water flume chute with glossy flowing water stream")
	fs.StringVar(&woodColor, "wood-color", "", "timber/bamboo base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&metalColor, "metal-color", "", "forged/cast iron base `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh waterwheel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh waterwheel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "overshot", "undershot", "noria", "steampunk", "paddleboat":
		default:
			return clikit.Usagef("-style must be overshot, undershot, noria, steampunk, or paddleboat, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0.4 || radius > 8.0 {
			return clikit.Usagef("-radius must be finite and in [0.4, 8.0], got %v", radius)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.15 || width > 4.0 {
			return clikit.Usagef("-width must be finite and in [0.15, 4.0], got %v", width)
		}
		if buckets < 8 || buckets > 32 {
			return clikit.Usagef("-buckets must be in [8, 32], got %d", buckets)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) {
			return clikit.Usagef("-angle must be finite, got %v", angle)
		}

		opts := authormeshweld.MeshWaterwheelOptions{
			Style:      style,
			Radius:     radius,
			Width:      width,
			Buckets:    buckets,
			Angle:      angle,
			Stand:      stand,
			Flume:      flume,
			WoodColor:  woodColor,
			MetalColor: metalColor,
		}

		rep, err := authormeshweld.WriteMeshWaterwheelGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mwwlResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshwaterwheel"},
			MeshWaterwheelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, buckets=%d, angle=%g, stand=%v, flume=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Buckets, rep.Angle, rep.Stand, rep.Flume, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
