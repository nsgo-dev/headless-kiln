package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshswingCommand = &command{
	name:    "meshswing",
	summary: "Generate procedural park swing sets, garden porch swings, tire swings, seesaws, and playground slides",
	define:  mswgDefine,
}

type mswgResult struct {
	result
	author.MeshSwingReport
}

func mswgDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshSwingOptions()
	var (
		outPath    string
		style      string
		width      float64
		height     float64
		seats      int
		swingAngle float64
		frameColor string
		seatColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style,
		fmt.Sprintf("playground prop `style`: %s", strings.Join(author.MeshSwingStyles(), ", ")))
	fs.Float64Var(&width, "width", defaults.Width, "overall frame `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall frame `height` along +Y in meters (> 0)")
	fs.IntVar(&seats, "seats", defaults.Seats, "number of suspended swing `seats` on park style (1..4)")
	fs.Float64Var(&swingAngle, "swing-angle", defaults.SwingAngle, "seat swing or seesaw tilt `angle` in degrees (-45..45)")
	fs.StringVar(&frameColor, "frame-color", "", "optional frame material `color` override in #RRGGBB hex")
	fs.StringVar(&seatColor, "seat-color", "", "optional seat, plank, tire, or chute `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshswing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshswing needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "park", "porch", "tire", "seesaw", "slide":
		default:
			return usagef("-style must be park, porch, tire, seesaw, or slide, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be finite and > 0, got %v", height)
		}
		if seats < 1 || seats > 4 {
			return usagef("-seats must be in [1, 4], got %d", seats)
		}
		if math.IsNaN(swingAngle) || math.IsInf(swingAngle, 0) || swingAngle < -45 || swingAngle > 45 {
			return usagef("-swing-angle must be finite and in [-45, 45], got %v", swingAngle)
		}

		opts := author.MeshSwingOptions{
			Style:      style,
			Width:      width,
			Height:     height,
			Seats:      seats,
			SwingAngle: swingAngle,
			FrameColor: frameColor,
			SeatColor:  seatColor,
		}

		rep, err := author.WriteMeshSwingGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "color") {
				return usagef("%v", err)
			}
			return err
		}

		doc := mswgResult{
			result:          result{Version: jsonVersion, Command: "meshswing"},
			MeshSwingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, width=%g, height=%g, seats=%d, angle=%g, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Seats, rep.SwingAngle, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
