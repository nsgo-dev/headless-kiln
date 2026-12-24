package meshph

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshphoneboothCommand = &clikit.Command{
	Name:    "meshphonebooth",
	Summary: "Generate grounded streetscape phone booths (british, retro, japanese, police, cyberpunk, k6, nyc, green-kiosk) with glass and lighting",
	Define:  mphbDefine,
}

type mphbResult struct {
	clikit.Result
	authormeshpotion.MeshPhoneboothReport
}

func mphbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPhoneboothOptions()
	var (
		outPath    string
		style      string
		height     float64
		doorAngle  float64
		lit        bool
		bodyColor  string
		glassColor string
		glowColor  string
		seed       int64
		asJSON     bool
		payphone   mpypbFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "phone booth `style`: british, retro, japanese, police, or cyberpunk, or k6, nyc or green-kiosk for the red K6 domed phone box, 1980s NYC folding-door payphone booth and green-frame Japanese telephone kiosk, which take -material, -width and -depth, -height 1.95 to 3.60 and -door-angle 0 to 85 (80 for nyc), and default to -height 2.45 and the door a quarter open")
	fs.Float64Var(&height, "height", defaults.Height, "overall booth `height` in meters")
	fs.Float64Var(&doorAngle, "door-angle", defaults.DoorAngle, "front door opening `angle` in degrees (0..110)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate interior ceiling lamp, top header sign, and beacon")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "frame/body base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "translucent glass `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive lamp/sign `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle geometry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	payphone.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh phonebooth takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh phonebooth needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mpypbStyles[style]; ok {
			return mpypbRun(a, set, mpypbArgs{style: style, height: height, doorAngle: doorAngle, lit: lit, seed: seed, out: outPath, asJSON: asJSON, flags: payphone})
		}
		switch style {
		case "british", "retro", "japanese", "police", "cyberpunk":
		default:
			return clikit.Usagef("-style must be british, retro, japanese, police, cyberpunk, k6, nyc, or green-kiosk, got %q", style)
		}
		for _, name := range mpypbOnly {
			if set[name] {
				return clikit.Usagef("-%s does not apply to -style %s", name, style)
			}
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(doorAngle) || math.IsInf(doorAngle, 0) || doorAngle < 0 || doorAngle > 110 {
			return clikit.Usagef("-door-angle must be in [0, 110], got %v", doorAngle)
		}

		opts := authormeshpotion.MeshPhoneboothOptions{
			Style:      style,
			Height:     height,
			DoorAngle:  doorAngle,
			Lit:        lit,
			BodyColor:  bodyColor,
			GlassColor: glassColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}

		rep, err := authormeshpotion.WriteMeshPhoneboothGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mphbResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshphonebooth"},
			MeshPhoneboothReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, door=%.0fdeg, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.DoorAngle, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
