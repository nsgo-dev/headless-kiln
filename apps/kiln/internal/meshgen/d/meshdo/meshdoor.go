package meshdo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdoorCommand = &clikit.Command{
	Name:    "meshdoor",
	Summary: "Generate modular game doorways and interactive doors (panel, dungeon, double, scifi, gate)",
	Define:  mdorDefine,
}

type mdorResult struct {
	clikit.Result
	authormeshfiretruck.MeshDoorReport
}

func mdorDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshDoorOptions()
	var (
		outPath       string
		style         string
		width         float64
		height        float64
		depth         float64
		openAngle     float64
		includeFrame  bool
		color         string
		frameColor    string
		hardwareColor string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "door `style`: panel, dungeon, double, scifi, or gate")
	fs.Float64Var(&width, "width", defaults.Width, "doorway `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "doorway `height` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "doorframe `depth` in meters (> 0)")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "hinge swing or slide `angle` in degrees (-120..120)")
	fs.BoolVar(&includeFrame, "frame", defaults.IncludeFrame, "include outer doorframe casing (false exports only the door leaf)")
	fs.StringVar(&color, "leaf-color", defaults.Color, "door leaf `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "doorframe `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.StringVar(&hardwareColor, "hardware-color", defaults.HardwareColor, "hardware/status strip `color` in #RRGGBB hex (empty uses the style's own color)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh door takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh door needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "panel", "dungeon", "double", "scifi", "gate":
		default:
			return clikit.Usagef("-style must be panel, dungeon, double, scifi, or gate, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < -120 || openAngle > 120 {
			return clikit.Usagef("-open-angle must be in [-120, 120], got %v", openAngle)
		}

		opts := authormeshfiretruck.MeshDoorOptions{
			Style:         style,
			Width:         width,
			Height:        height,
			Depth:         depth,
			OpenAngle:     openAngle,
			IncludeFrame:  includeFrame,
			Color:         color,
			FrameColor:    frameColor,
			HardwareColor: hardwareColor,
		}

		rep, err := authormeshfiretruck.WriteMeshDoorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdorResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshdoor"},
			MeshDoorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, open=%.0fdeg, frame=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Depth, rep.OpenAngle, rep.IncludeFrame, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
