package meshhe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhelicopterCommand = &clikit.Command{
	Name:    "meshhelicopter",
	Summary: "Generate procedural utility, gunship, civilian, cargo, and VTOL helicopter GLBs",
	Define:  mhlcDefine,
}

type mhlcResult struct {
	clikit.Result
	authormeshhydrant.MeshHelicopterReport
}

func mhlcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHelicopterOptions()
	var (
		outPath    string
		style      string
		length     float64
		rotorAngle float64
		glow       bool
		hullColor  string
		glassColor string
		trimColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "helicopter `style`: utility, gunship, civilian, cargo, or vtol")
	fs.Float64Var(&length, "length", defaults.Length, "overall fuselage `length` in meters (> 0)")
	fs.Float64Var(&rotorAngle, "rotor-angle", defaults.RotorAngle, "main rotor spin `angle` in degrees")
	fs.BoolVar(&glow, "glow", defaults.Glow, "illuminate navigation strobes and VTOL thruster cores")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "fuselage hull PBR base `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "cockpit canopy PBR base `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "rotors and landing gear PBR base `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh helicopter takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh helicopter needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "utility", "gunship", "civilian", "cargo", "vtol":
		default:
			return clikit.Usagef("-style must be utility, gunship, civilian, cargo, or vtol, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(rotorAngle) || math.IsInf(rotorAngle, 0) {
			return clikit.Usagef("-rotor-angle must be finite, got %v", rotorAngle)
		}

		opts := authormeshhydrant.MeshHelicopterOptions{
			Style:      style,
			Length:     length,
			RotorAngle: rotorAngle,
			Glow:       glow,
			HullColor:  hullColor,
			GlassColor: glassColor,
			TrimColor:  trimColor,
		}

		rep, err := authormeshhydrant.WriteMeshHelicopterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhlcResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshhelicopter"},
			MeshHelicopterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.3g, rotor-angle=%.3g, glow=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.RotorAngle, rep.Glow, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
