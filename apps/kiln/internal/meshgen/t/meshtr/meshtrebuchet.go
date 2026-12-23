package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtrebuchetCommand = &clikit.Command{
	Name:    "meshtrebuchet",
	Summary: "Generate procedural medieval and fantasy trebuchet siege engine GLBs (counterweight, warwolf, traction, rampart, arcane)",
	Define:  mtrebDefine,
}

type mtrebResult struct {
	clikit.Result
	authormeshuvcopy.MeshTrebuchetReport
}

func mtrebDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTrebuchetOptions()
	var (
		outPath     string
		preset      string
		length      float64
		width       float64
		height      float64
		armAngle    float64
		wheelRadius float64
		segments    int
		seed        int64
		woodColor   string
		ironColor   string
		stoneColor  string
		ropeColor   string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "trebuchet `preset`: counterweight, warwolf, traction, rampart, or arcane")
	fs.Float64Var(&length, "length", defaults.Length, "overall chassis `length` in meters [1.5, 40]")
	fs.Float64Var(&width, "width", defaults.Width, "overall frame `width` in meters [0.8, 25]")
	fs.Float64Var(&height, "height", defaults.Height, "overall frame `height` in meters [1.5, 40]")
	fs.Float64Var(&armAngle, "arm-angle", defaults.ArmAngle, "throwing arm pose `degrees` [-45, 75]")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "transport wheel `radius` in meters [0.15, 2.5]")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, axles, ropes, and projectiles [6, 48]")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stone faceting and detail variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber frame and beam `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&ironColor, "iron-color", defaults.IronColor, "forged iron or gilded bronze hardware `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "stone boulder or arcane crystal `color` in #RRGGBB hex (default depends on preset)")
	fs.StringVar(&ropeColor, "rope-color", defaults.RopeColor, "hemp rope sling and cordage `color` in #RRGGBB hex (default depends on preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trebuchet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trebuchet needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "counterweight", "warwolf", "traction", "rampart", "arcane":
		default:
			return clikit.Usagef("-preset must be counterweight, warwolf, traction, rampart, or arcane, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 1.5 || length > 40 {
			return clikit.Usagef("-length must be finite and in [1.5, 40], got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.8 || width > 25 {
			return clikit.Usagef("-width must be finite and in [0.8, 25], got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 1.5 || height > 40 {
			return clikit.Usagef("-height must be finite and in [1.5, 40], got %v", height)
		}
		if math.IsNaN(armAngle) || math.IsInf(armAngle, 0) || armAngle < -45 || armAngle > 75 {
			return clikit.Usagef("-arm-angle must be finite and in [-45, 75], got %v", armAngle)
		}
		if math.IsNaN(wheelRadius) || math.IsInf(wheelRadius, 0) || wheelRadius < 0.15 || wheelRadius > 2.5 {
			return clikit.Usagef("-wheel-radius must be finite and in [0.15, 2.5], got %v", wheelRadius)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTrebuchetOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			ArmAngle:    armAngle,
			WheelRadius: wheelRadius,
			Segments:    segments,
			Seed:        seed,
			WoodColor:   woodColor,
			IronColor:   ironColor,
			StoneColor:  stoneColor,
			RopeColor:   ropeColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTrebuchetGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrebResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshtrebuchet"},
			MeshTrebuchetReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, %.2fx%.2fx%.2fm, arm=%.1fdeg, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.ArmAngle,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
