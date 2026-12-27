package meshse

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshserverrackCommand = &clikit.Command{
	Name:    "meshserverrack",
	Summary: "Generate procedural datacenter, network, retro tape mainframe, tactical, quantum AI, blade enterprise, liquid-cooled and mainframe server rack GLBs",
	Define:  msvrDefine,
}

type msvrResult struct {
	clikit.Result
	authorcrowd.MeshServerrackReport
}

func msvrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshServerrackOptions()
	var (
		outPath      string
		preset       string
		width        float64
		depth        float64
		height       float64
		units        int
		doorOpen     float64
		cables       bool
		segments     int
		seed         int64
		chassisColor string
		metalColor   string
		glassColor   string
		ledAColor    string
		ledBColor    string
		asJSON       bool
		blade        msvblFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "server rack `style`: datacenter, network, retro, tactical, or quantum, or enterprise, liquid or mainframe for the blade server cabinet, liquid-cooled AI supercomputer and retro tape-drive mainframe, which take -material and -lit, -units 4 to 24 blade slots and -door-open-angle 0 or 108, and default to 0.80 x 1.10 x 2.10 m with 12 slots; kiln gen mesh mainframe is the full version of retro and mainframe, and kiln gen mesh supercomputer makes supercomputers that fill a room")
	fs.Float64Var(&width, "width", defaults.Width, "cabinet `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "cabinet `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "cabinet `height` in meters (0 uses style default)")
	fs.IntVar(&units, "units", defaults.Units, "rack unit `count` U in [4, 48] (0 uses style default)")
	fs.Float64Var(&doorOpen, "door-open-angle", defaults.DoorOpen, "front door opening `angle` in degrees [0, 135]")
	fs.BoolVar(&cables, "cables", defaults.Cables, "include patch cables, conduits, or liquid-coolant tubes")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylinders, reels, and cables (6..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for blade layout, LEDs, and cables")
	fs.StringVar(&chassisColor, "chassis-color", "", "optional `#RRGGBB` override for cabinet/frame steel material")
	fs.StringVar(&metalColor, "metal-color", "", "optional `#RRGGBB` override for brushed aluminum faceplates and hardware")
	fs.StringVar(&glassColor, "glass-color", "", "optional `#RRGGBB` override for tinted glass door/window material")
	fs.StringVar(&ledAColor, "led-a-color", "", "optional `#RRGGBB` override for primary emissive status LEDs / coolant tubes")
	fs.StringVar(&ledBColor, "led-b-color", "", "optional `#RRGGBB` override for secondary emissive status LEDs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	blade.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh serverrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh serverrack needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if msvblValidStyle(preset) {
			return msvblRun(a, set, msvblArgs{
				preset: preset, width: width, depth: depth, height: height, units: units, doorOpen: doorOpen, seed: seed, out: outPath, asJSON: asJSON, flags: blade,
			})
		}
		switch preset {
		case "datacenter", "network", "retro", "tactical", "quantum":
		default:
			return clikit.Usagef("-style must be datacenter, network, retro, tactical, quantum, enterprise, liquid, or mainframe, got %q", preset)
		}
		for _, name := range msvblOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style enterprise, liquid, or mainframe only", name)
			}
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if units != 0 && (units < 4 || units > 48) {
			return clikit.Usagef("-units must be 0 or in [4, 48], got %d", units)
		}
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 135 {
			return clikit.Usagef("-door-open-angle must be finite and in [0, 135], got %v", doorOpen)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authorcrowd.MeshServerrackOptions{
			Preset:       preset,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Units:        units,
			DoorOpen:     doorOpen,
			Cables:       cables,
			Segments:     segments,
			Seed:         seed,
			ChassisColor: strings.TrimSpace(chassisColor),
			MetalColor:   strings.TrimSpace(metalColor),
			GlassColor:   strings.TrimSpace(glassColor),
			LedAColor:    strings.TrimSpace(ledAColor),
			LedBColor:    strings.TrimSpace(ledBColor),
		}

		rep, err := authorcrowd.WriteMeshServerrackGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msvrResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshserverrack"},
			MeshServerrackReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, units=%dU, doorOpen=%.0f, cables=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Units, rep.DoorOpen, rep.Cables,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
