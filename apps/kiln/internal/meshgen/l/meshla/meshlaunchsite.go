package meshla

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlaunchsiteCommand = &clikit.Command{
	Name:    "meshlaunchsite",
	Summary: "Generate procedural rocket launchsite megastructure GLBs (orbital, silo, seaplatform, massdriver, retro)",
	Define:  mlchDefine,
}

type mlchResult struct {
	clikit.Result
	authormeshlightmap.MeshLaunchsiteReport
}

func mlchDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLaunchsiteOptions()
	var (
		outPath       string
		preset        string
		padRadius     float64
		towerHeight   float64
		swingArms     int
		masts         int
		doorOpen      float64
		segments      int
		seed          int64
		concreteColor string
		steelColor    string
		tankColor     string
		warningColor  string
		glowColor     string
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "launchsite `style`: orbital, silo, seaplatform, massdriver, or retro; kiln gen mesh silobunker is the full version of silo")
	fs.Float64Var(&padRadius, "pad-radius", defaults.PadRadius, "overall launchpad base `radius` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "umbilical tower, crane, or railgun ramp `height` in meters (> 0)")
	fs.IntVar(&swingArms, "swing-arms", defaults.SwingArms, "number of umbilical swing arms, service platforms, or accelerator `coils` (0..12)")
	fs.IntVar(&masts, "masts", defaults.Masts, "number of perimeter lightning or floodlight `masts` (0..12)")
	fs.Float64Var(&doorOpen, "door-open", defaults.DoorOpen, "blast door slide, swing-arm retraction, or sled `fraction` (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial cylinder and sphere `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for layout variation")
	fs.StringVar(&concreteColor, "concrete-color", defaults.ConcreteColor, "reinforced concrete pad and bunker `color` in #RRGGBB hex")
	fs.StringVar(&steelColor, "steel-color", defaults.SteelColor, "painted steel tower, truss, and blast-door `color` in #RRGGBB hex")
	fs.StringVar(&tankColor, "tank-color", defaults.TankColor, "cryogenic tank, dome, and crew walkway `color` in #RRGGBB hex")
	fs.StringVar(&warningColor, "warning-color", defaults.WarningColor, "hazard bollard, stripe, and clamp `color` in #RRGGBB hex")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive beacon, floodlight, and accelerator coil `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh launchsite takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh launchsite needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "orbital", "silo", "seaplatform", "massdriver", "retro":
		default:
			return clikit.Usagef("-style must be orbital, silo, seaplatform, massdriver, or retro, got %q", preset)
		}

		if math.IsNaN(padRadius) || math.IsInf(padRadius, 0) || padRadius <= 0 {
			return clikit.Usagef("-pad-radius must be finite and > 0, got %v", padRadius)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight <= 0 {
			return clikit.Usagef("-tower-height must be finite and > 0, got %v", towerHeight)
		}
		if swingArms < 0 || swingArms > 12 {
			return clikit.Usagef("-swing-arms must be in [0, 12], got %d", swingArms)
		}
		if masts < 0 || masts > 12 {
			return clikit.Usagef("-masts must be in [0, 12], got %d", masts)
		}
		if math.IsNaN(doorOpen) || math.IsInf(doorOpen, 0) || doorOpen < 0 || doorOpen > 1 {
			return clikit.Usagef("-door-open must be in [0, 1], got %v", doorOpen)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshlightmap.MeshLaunchsiteOptions{
			Preset:        preset,
			PadRadius:     padRadius,
			TowerHeight:   towerHeight,
			SwingArms:     swingArms,
			Masts:         masts,
			DoorOpen:      doorOpen,
			Segments:      segments,
			Seed:          seed,
			ConcreteColor: concreteColor,
			SteelColor:    steelColor,
			TankColor:     tankColor,
			WarningColor:  warningColor,
			GlowColor:     glowColor,
		}

		rep, err := authormeshlightmap.WriteMeshLaunchsiteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlchResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshlaunchsite"},
			MeshLaunchsiteReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, padRadius=%.2f, towerHeight=%.2f, swingArms=%d, masts=%d, doorOpen=%.2f, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.PadRadius, rep.TowerHeight, rep.SwingArms, rep.Masts, rep.DoorOpen, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
