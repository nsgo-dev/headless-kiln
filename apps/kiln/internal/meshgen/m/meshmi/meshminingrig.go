package meshmi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/w/meshwe"
)

var MeshminingrigCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshminingrig",
	Summary: "Generate procedural mining rig GLBs (bucketwheel, headframe, drillrig, scifi, stampmill) with multi-material PBR, and a timber mine shaft headframe",
	Define:  mmngDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"timber-headframe", "mineshaft"}},
	Command: meshwe.MineshaftCommand,
})

type mmngResult struct {
	clikit.Result
	authormeshbook.MeshMiningrigReport
}

func mmngDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshMiningrigOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		wheelRadius float64
		boomAngle   float64
		buckets     int
		segments    int
		seed        int64
		steelColor  string
		paintColor  string
		accentColor string
		trackColor  string
		glowColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "mining rig `style`: bucketwheel, headframe, drillrig, scifi, or stampmill; kiln gen mesh drillrig is the full version of drillrig, and kiln gen mesh crusher -style stamp makes an open stamp mill")
	fs.Float64Var(&length, "length", defaults.Length, "overall rig `length` in meters (0 = style default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall rig `width` in meters (0 = style default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall rig `height` in meters (0 = style default)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "bucket wheel, sheave pulley, drill head, plasma collar, or flywheel `radius` in meters (0 = style default)")
	fs.Float64Var(&boomAngle, "boom-angle", defaults.BoomAngle, "boom, backstay, mast, or ore chute elevation `degrees` (-30..75)")
	fs.IntVar(&buckets, "buckets", defaults.Buckets, "digging buckets, pulley spokes, drill cutters, ore pods, or stamps `count` (0 = style default, 4..32)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial cylinder and wheel tessellation `segments` (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for phase and detail variation")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "structural steel or timber truss `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "painted superstructure, body, or shed `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "safety handrail and trim `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&trackColor, "track-color", defaults.TrackColor, "forged-steel buckets, tracks, cables, or stamps `color` in #RRGGBB hex (empty = style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive work floodlights, beacons, or plasma beam `color` in #RRGGBB hex (empty = style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh miningrig takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh miningrig needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "bucketwheel", "headframe", "drillrig", "scifi", "stampmill":
		default:
			return clikit.Usagef("-style must be bucketwheel, headframe, drillrig, scifi, or stampmill, got %q", preset)
		}

		var lengthSet, widthSet, heightSet, wheelSet, bucketsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "length":
				lengthSet = true
			case "width":
				widthSet = true
			case "height":
				heightSet = true
			case "wheel-radius":
				wheelSet = true
			case "buckets":
				bucketsSet = true
			}
		})

		if math.IsNaN(length) || math.IsInf(length, 0) || (lengthSet && length <= 0) {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || (widthSet && width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (heightSet && height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || (wheelSet && wheelRadius <= 0) {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if math.IsNaN(boomAngle) || math.IsInf(boomAngle, 0) || boomAngle < -30 || boomAngle > 75 {
			return clikit.Usagef("-boom-angle must be finite and in [-30, 75], got %v", boomAngle)
		}
		if bucketsSet && (buckets < 4 || buckets > 32) {
			return clikit.Usagef("-buckets must be in [4, 32], got %d", buckets)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshbook.MeshMiningrigOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			WheelRadius: wheelRadius,
			BoomAngle:   boomAngle,
			Buckets:     buckets,
			Segments:    segments,
			Seed:        seed,
			SteelColor:  steelColor,
			PaintColor:  paintColor,
			AccentColor: accentColor,
			TrackColor:  trackColor,
			GlowColor:   glowColor,
		}

		rep, err := authormeshbook.WriteMeshMiningrigGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmngResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshminingrig"},
			MeshMiningrigReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, l=%.2f, w=%.2f, h=%.2f, wheel=%.2f, boom=%.1f, buckets=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.WheelRadius, rep.BoomAngle,
				rep.Buckets, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
