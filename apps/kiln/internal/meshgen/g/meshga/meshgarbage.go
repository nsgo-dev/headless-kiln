package meshga

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgarbageCommand = &clikit.Command{
	Name:    "meshgarbage",
	Summary: "Generate procedural municipal garbage truck, recycling truck, street sweeper, and roll-off hauler GLBs (rearloader, frontloader, recycling, sweeper, rolloff, rear-compactor, front-dumpster, sideloader)",
	Define:  mgrbDefine,
}

type mgrbResult struct {
	clikit.Result
	authormeshglobe.MeshGarbageReport
}

func mgrbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGarbageOptions()
	var (
		outPath       string
		preset        string
		length        float64
		width         float64
		height        float64
		tailgateAngle float64
		armAngle      float64
		wheelRadius   float64
		segments      int
		seed          int64
		cabColor      string
		bodyColor     string
		steelColor    string
		tireColor     string
		glassColor    string
		lightColor    string
		asJSON        bool
		truck         mgrbtFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "vehicle `style`: rearloader, frontloader, recycling, sweeper, or rolloff, or rear-compactor, front-dumpster, or sideloader for the 3-axle rear-loading refuse compactor, front-loading dumpster fork truck and automated side-arm truck, which take -active and -lit and keep their own size unless -width, -length or -height is set; kiln gen mesh streetsweeper is the full version of sweeper")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (> 0)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (> 0)")
	fs.Float64Var(&tailgateAngle, "tailgate-angle", defaults.TailgateAngle, "rear hopper tailgate or roll-off tilt `angle` in degrees (0..75)")
	fs.Float64Var(&armAngle, "arm-angle", defaults.ArmAngle, "compactor blade, fork arm, grabber, or brush `angle` in degrees (-30..120)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "truck wheel outer `radius` in meters (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, cylinders, and beacons (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware detail variation")
	fs.StringVar(&cabColor, "cab-color", defaults.CabColor, "painted cab PBR base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "painted compactor body or skip-bin PBR base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "dark steel chassis, hydraulics, and rails PBR base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "heavy rubber tire PBR base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted cab glass PBR base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive roof beacon and work-light `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	truck.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh garbage takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh garbage needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mgrbtStyles[preset]; ok {
			return mgrbtRun(a, set, mgrbtArgs{
				preset: preset, width: width, length: length, height: height, seed: seed, out: outPath, asJSON: asJSON, flags: truck,
			})
		}
		switch preset {
		case "rearloader", "frontloader", "recycling", "sweeper", "rolloff":
		default:
			return clikit.Usagef("-style must be rearloader, frontloader, recycling, sweeper, rolloff, rear-compactor, front-dumpster, or sideloader, got %q", preset)
		}
		for _, name := range mgrbtOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style rear-compactor, front-dumpster, or sideloader only", name)
			}
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(tailgateAngle) || math.IsInf(tailgateAngle, 0) || tailgateAngle < 0 || tailgateAngle > 75 {
			return clikit.Usagef("-tailgate-angle must be in [0, 75], got %v", tailgateAngle)
		}
		if math.IsNaN(armAngle) || math.IsInf(armAngle, 0) || armAngle < -30 || armAngle > 120 {
			return clikit.Usagef("-arm-angle must be in [-30, 120], got %v", armAngle)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius <= 0 {
			return clikit.Usagef("-wheel-radius must be finite and > 0, got %v", wheelRadius)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshglobe.MeshGarbageOptions{
			Preset:        preset,
			Length:        length,
			Width:         width,
			Height:        height,
			TailgateAngle: tailgateAngle,
			ArmAngle:      armAngle,
			WheelRadius:   wheelRadius,
			Segments:      segments,
			Seed:          seed,
			CabColor:      cabColor,
			BodyColor:     bodyColor,
			SteelColor:    steelColor,
			TireColor:     tireColor,
			GlassColor:    glassColor,
			LightColor:    lightColor,
		}

		rep, err := authormeshglobe.WriteMeshGarbageGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrbResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshgarbage"},
			MeshGarbageReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
