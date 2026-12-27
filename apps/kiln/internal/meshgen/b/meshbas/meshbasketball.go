package meshbas

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbasketballCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbasketball",
	Summary: "Generate procedural NBA arena hoop, streetball gooseneck hoop, portable driveway hoop, indoor half-court, and Pop-A-Shot arcade basketball GLBs, and plain street, arena, driveway and yard basketball hoops",
	Define:  mbskDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"street-hoop", "street"}, {"arena-hoop", "arena"}, {"driveway-hoop", "driveway"}},
	Command: mbkhpCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"padded-arena", "arena"}, {"slatted-street", "street"}, {"yard", "yard"}},
	Command: mhpblCommand,
})

type mbskResult struct {
	clikit.Result
	authormeshbathtub.MeshBasketballReport
}

func mbskDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBasketballOptions()
	var (
		outPath         string
		preset          string
		height          float64
		backboardWidth  float64
		backboardHeight float64
		rimRadius       float64
		shotClock       bool
		ball            bool
		segments        int
		seed            int64
		postColor       string
		padColor        string
		glassColor      string
		rimColor        string
		netColor        string
		ballColor       string
		asJSON          bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "basketball prop `style`: arena, streetball, driveway, court, or arcade; the last six take -width, the backboard's, -depth and -lit instead of the color, backboard, rim, shot-clock and segments flags")
	fs.Float64Var(&height, "height", defaults.Height, "rim `height` above floor in meters (> 0; scales arcade unit proportionally)")
	fs.Float64Var(&backboardWidth, "backboard-width", defaults.BackboardWidth, "backboard `width` in meters (> 0)")
	fs.Float64Var(&backboardHeight, "backboard-height", defaults.BackboardHeight, "backboard `height` in meters (> 0)")
	fs.Float64Var(&rimRadius, "rim-radius", defaults.RimRadius, "breakaway steel rim `radius` in meters (> 0)")
	fs.BoolVar(&shotClock, "shot-clock", defaults.ShotClock, "include glowing LED 24-second shot clock or arcade scoreboard")
	fs.BoolVar(&ball, "ball", defaults.Ball, "include ribbed leather basketball(s) with black seams")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial mesh `segments` for poles, rims, and basketballs (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for ball placement and clock variation")
	fs.StringVar(&postColor, "post-color", "", "steel stanchion, gooseneck, or frame `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&padColor, "pad-color", "", "protective foam padding, ballast base, or ramp `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&glassColor, "glass-color", "", "tempered glass, acrylic, or backboard panel `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&rimColor, "rim-color", "", "breakaway steel rim `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&netColor, "net-color", "", "braided nylon or metallic chain net `color` in #RRGGBB hex (default: style palette)")
	fs.StringVar(&ballColor, "ball-color", "", "pebbled leather basketball `color` in #RRGGBB hex (default: style palette)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh basketball takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh basketball needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "arena", "streetball", "driveway", "court", "arcade":
		default:
			return clikit.Usagef("-style must be arena, streetball, driveway, court, or arcade, got %q", preset)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(backboardWidth) || math.IsInf(backboardWidth, 0) || backboardWidth <= 0 {
			return clikit.Usagef("-backboard-width must be finite and > 0, got %v", backboardWidth)
		}
		if math.IsNaN(backboardHeight) || math.IsInf(backboardHeight, 0) || backboardHeight <= 0 {
			return clikit.Usagef("-backboard-height must be finite and > 0, got %v", backboardHeight)
		}
		if math.IsNaN(rimRadius) || math.IsInf(rimRadius, 0) || rimRadius <= 0 {
			return clikit.Usagef("-rim-radius must be finite and > 0, got %v", rimRadius)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshbathtub.MeshBasketballOptions{
			Preset:          preset,
			Height:          height,
			BackboardWidth:  backboardWidth,
			BackboardHeight: backboardHeight,
			RimRadius:       rimRadius,
			ShotClock:       shotClock,
			Ball:            ball,
			Segments:        segments,
			Seed:            seed,
			PostColor:       postColor,
			PadColor:        padColor,
			GlassColor:      glassColor,
			RimColor:        rimColor,
			NetColor:        netColor,
			BallColor:       ballColor,
		}

		rep, err := authormeshbathtub.WriteMeshBasketballGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbskResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshbasketball"},
			MeshBasketballReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, height=%.2f, shotClock=%t, ball=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Height, rep.ShotClock, rep.Ball, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
