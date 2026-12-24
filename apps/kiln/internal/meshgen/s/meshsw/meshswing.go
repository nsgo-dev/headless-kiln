package meshsw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshswingCommand = &clikit.Command{
	Name:    "meshswing",
	Summary: "Generate procedural park swing sets, garden porch swings, tire swings, seesaws, playground slides, steel A-frame swing sets, porch swing arbors, and tire-swing stands",
	Define:  mswgDefine,
}

type mswgResult struct {
	clikit.Result
	authormeshtelevision.MeshSwingReport
}

func mswgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshSwingOptions()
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
		frame      mswfrFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style,
		fmt.Sprintf("playground prop `style`: %s; or steel-aframe, porch-arbor or tire-stand for the playground steel A-frame swing set, garden timber porch swing arbor and rustic tire-swing stand, which take -depth and -seed, -swing-angle -30 to 30, and default to -width 3.2, -height 2.5, -seats 2 and -seed 1 (kiln gen mesh seesaw and kiln gen mesh slideset make fuller seesaws and slides)", strings.Join(authormeshtelevision.MeshSwingStyles(), ", ")))
	fs.Float64Var(&width, "width", defaults.Width, "overall frame `width` along X in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall frame `height` along +Y in meters (> 0)")
	fs.IntVar(&seats, "seats", defaults.Seats, "number of suspended swing `seats` on park style (1..4)")
	fs.Float64Var(&swingAngle, "swing-angle", defaults.SwingAngle, "seat swing or seesaw tilt `angle` in degrees (-45..45)")
	fs.StringVar(&frameColor, "frame-color", "", "optional frame material `color` override in #RRGGBB hex")
	fs.StringVar(&seatColor, "seat-color", "", "optional seat, plank, tire, or chute `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	frame.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh swing takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh swing needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mswfrStyles[style]; ok {
			return mswfrRun(a, set, mswfrArgs{style: style, width: width, height: height, seats: seats, swing: swingAngle, out: outPath, asJSON: asJSON, flags: frame})
		}
		switch style {
		case "park", "porch", "tire", "seesaw", "slide":
		default:
			return clikit.Usagef("-style must be park, porch, tire, seesaw, slide, steel-aframe, porch-arbor, or tire-stand, got %q", style)
		}
		for _, name := range mswfrOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, style)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if seats < 1 || seats > 4 {
			return clikit.Usagef("-seats must be in [1, 4], got %d", seats)
		}
		if math.IsNaN(swingAngle) || math.IsInf(swingAngle, 0) || swingAngle < -45 || swingAngle > 45 {
			return clikit.Usagef("-swing-angle must be finite and in [-45, 45], got %v", swingAngle)
		}

		opts := authormeshtelevision.MeshSwingOptions{
			Style:      style,
			Width:      width,
			Height:     height,
			Seats:      seats,
			SwingAngle: swingAngle,
			FrameColor: frameColor,
			SeatColor:  seatColor,
		}

		rep, err := authormeshtelevision.WriteMeshSwingGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mswgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshswing"},
			MeshSwingReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%g, height=%g, seats=%d, angle=%g, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Height, rep.Seats, rep.SwingAngle, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
