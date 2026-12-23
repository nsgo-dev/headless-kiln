package meshfi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshfiretruckCommand = &clikit.Command{
	Name:    "meshfiretruck",
	Summary: "Generate procedural aerial-ladder, pumper, airport ARFF, wildland brush, vintage, aerial turntable ladder, deck-gun pumper, and 6x6 crash tender fire truck GLBs",
	Define:  mftrDefine,
}

type mftrResult struct {
	clikit.Result
	authormeshfiretruck.MeshFiretruckReport
}

func mftrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshFiretruckOptions()
	var (
		outPath      string
		preset       string
		length       float64
		width        float64
		height       float64
		ladderAngle  float64
		ladderExtend float64
		ladderYaw    float64
		segments     int
		seed         int64
		paintColor   string
		stripeColor  string
		chromeColor  string
		tireColor    string
		lightColor   string
		asJSON       bool
		engine       mfengFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "fire truck `preset`: ladder, pumper, airport, brush, or vintage, or turntable, deck-gun, or crash for the municipal aerial turntable ladder engine, engine-company pumper with a deck gun and 6x6 airport foam crash tender, which take -lit, raise the ladder or monitor 25 degrees and keep their own size unless -width, -length or -height is set")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall cab/body `height` in meters (0 uses preset default)")
	fs.Float64Var(&ladderAngle, "ladder-angle", defaults.LadderAngle, "aerial ladder or turret elevation `degrees` (0..80)")
	fs.Float64Var(&ladderExtend, "ladder-extend", defaults.LadderExtend, "aerial ladder or turret boom `extension` factor (0..1)")
	fs.Float64Var(&ladderYaw, "ladder-yaw", defaults.LadderYaw, "turntable or turret yaw `degrees` (-180..180)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, cylinders, and bells (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle wheel and hardware variation")
	fs.StringVar(&paintColor, "paint-color", "", "cab and body paint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&stripeColor, "stripe-color", "", "reflective stripe or brass accent `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&chromeColor, "chrome-color", "", "chrome grille, bumper, and ladder `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", "", "matte rubber tire `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive emergency lightbar `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	engine.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh firetruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh firetruck needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mfengStyles[preset]; ok {
			return mfengRun(a, set, mfengArgs{
				preset: preset, width: width, length: length, height: height, elev: ladderAngle, seed: seed, out: outPath, asJSON: asJSON, flags: engine,
			})
		}
		switch preset {
		case "ladder", "pumper", "airport", "brush", "vintage":
		default:
			return clikit.Usagef("-preset must be ladder, pumper, airport, brush, vintage, turntable, deck-gun, or crash, got %q", preset)
		}
		for _, name := range mfengOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset turntable, deck-gun, or crash only", name)
			}
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(ladderAngle) || math.IsInf(ladderAngle, 0) || ladderAngle < 0 || ladderAngle > 80 {
			return clikit.Usagef("-ladder-angle must be in [0, 80], got %v", ladderAngle)
		}
		if math.IsNaN(ladderExtend) || math.IsInf(ladderExtend, 0) || ladderExtend < 0 || ladderExtend > 1 {
			return clikit.Usagef("-ladder-extend must be in [0, 1], got %v", ladderExtend)
		}
		if math.IsNaN(ladderYaw) || math.IsInf(ladderYaw, 0) || ladderYaw < -180 || ladderYaw > 180 {
			return clikit.Usagef("-ladder-yaw must be in [-180, 180], got %v", ladderYaw)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshfiretruck.MeshFiretruckOptions{
			Preset:       preset,
			Length:       length,
			Width:        width,
			Height:       height,
			LadderAngle:  ladderAngle,
			LadderExtend: ladderExtend,
			LadderYaw:    ladderYaw,
			Segments:     segments,
			Seed:         seed,
			PaintColor:   paintColor,
			StripeColor:  stripeColor,
			ChromeColor:  chromeColor,
			TireColor:    tireColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshfiretruck.WriteMeshFiretruckGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mftrResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshfiretruck"},
			MeshFiretruckReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2fm, angle=%.1f, extend=%.2f, yaw=%.1f, verts=%d, tris=%d, submeshes=%d, %d bytes)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.LadderAngle, rep.LadderExtend, rep.LadderYaw,
				rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
