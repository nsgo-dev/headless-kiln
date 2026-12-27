package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtrackCommand = &clikit.Command{
	Name:    "meshtrack",
	Summary: "Generate procedural modular railway track, minecart rail, tramway, buffer stop, and monorail guideway GLBs",
	Define:  mtrkDefine,
}

type mtrkResult struct {
	clikit.Result
	authormeshuvcopy.MeshTrackReport
}

func mtrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTrackOptions()
	var (
		outPath      string
		style        string
		length       float64
		gauge        float64
		curve        float64
		ballast      bool
		glow         bool
		railColor    string
		tieColor     string
		ballastColor string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "track `style`: railroad, minecart, tram, bumper, or monorail; kiln gen mesh trainbuffer is the full version of bumper; kiln gen mesh monorail makes the train on its guideway")
	fs.Float64Var(&length, "length", defaults.Length, "track segment arc `length` in meters (1.0..40.0)")
	fs.Float64Var(&gauge, "gauge", defaults.Gauge, "rail `gauge` spacing in meters (0 uses style default: 1.435 standard, 0.75 minecart, 0.85 monorail)")
	fs.Float64Var(&curve, "curve", defaults.Curve, "horizontal bend arc `angle` in degrees (-90..90)")
	fs.BoolVar(&ballast, "ballast", true, "include trapezoidal gravel ballast embankment bed (default true for railroad/bumper, false for others)")
	fs.BoolVar(&glow, "lit", true, "include emissive alignment guide strips on monorail guideway (default true for monorail, false for others)")
	fs.StringVar(&railColor, "rail-color", "", "steel rail base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&tieColor, "tie-color", "", "sleeper/tie or beam base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&ballastColor, "ballast-color", "", "ballast/slab base `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh track takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh track needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "railroad", "minecart", "tram", "bumper", "monorail":
		default:
			return clikit.Usagef("-style must be railroad, minecart, tram, bumper, or monorail, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.0 || length > 40.0 {
			return clikit.Usagef("-length must be finite and in [1.0, 40.0], got %v", length)
		}
		if math.IsNaN(gauge) || math.IsInf(gauge, 0) || (gauge != 0 && (gauge < 0.4 || gauge > 3.0)) {
			return clikit.Usagef("-gauge must be 0 (style default) or finite in [0.4, 3.0], got %v", gauge)
		}
		if math.IsNaN(curve) || math.IsInf(curve, 0) || curve < -90.0 || curve > 90.0 {
			return clikit.Usagef("-curve must be finite and in [-90, 90], got %v", curve)
		}

		ballastExplicit := false
		glowExplicit := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "ballast":
				ballastExplicit = true
			case "lit":
				glowExplicit = true
			}
		})
		var ballastPtr *bool
		if ballastExplicit {
			v := ballast
			ballastPtr = &v
		}
		var glowPtr *bool
		if glowExplicit {
			v := glow
			glowPtr = &v
		}

		opts := authormeshuvcopy.MeshTrackOptions{
			Style:        style,
			Length:       length,
			Gauge:        gauge,
			Curve:        curve,
			Ballast:      ballastPtr,
			Glow:         glowPtr,
			RailColor:    railColor,
			TieColor:     tieColor,
			BallastColor: ballastColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTrackGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrkResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshtrack"},
			MeshTrackReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, gauge=%.3f, curve=%.1f, ballast=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Gauge, rep.Curve, rep.Ballast, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
