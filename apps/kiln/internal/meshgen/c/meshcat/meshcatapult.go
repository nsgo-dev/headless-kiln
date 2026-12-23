package meshcat

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcatapultCommand = &clikit.Command{
	Name:    "meshcatapult",
	Summary: "Generate a procedural medieval siege engine GLB (mangonel, trebuchet, onager, ram, warwagon, torsion-onager, iron-mangonel, or firepot)",
	Define:  mctpDefine,
}

type mctpResult struct {
	clikit.Result
	authormeshcatapult.MeshCatapultReport
}

func mctpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCatapultOptions()
	var (
		outPath    string
		style      string
		length     float64
		height     float64
		armAngle   float64
		loaded     bool
		woodColor  string
		metalColor string
		stoneColor string
		seed       int64
		asJSON     bool
		siege      mctpsFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "siege engine `style`: mangonel, trebuchet, onager, ram, or warwagon, or torsion-onager, iron-mangonel, or firepot for the Roman torsion onager, iron-banded mangonel and fire-pot incendiary launcher, which take -width and -lit, raise -arm-angle from 22 (cocked) to 82 (fired) degrees with 43 as default, and reject -loaded and the color flags (kiln gen mesh trebuchet and kiln gen mesh batteringram make fuller trebuchets and battering rams)")
	fs.Float64Var(&length, "length", defaults.Length, "overall chassis `length` in metres [0.5, 50]")
	fs.Float64Var(&height, "height", defaults.Height, "overall frame `height` in metres [0.5, 50]")
	fs.Float64Var(&armAngle, "arm-angle", defaults.ArmAngle, "throwing arm or ram pose `degrees` [0, 90]")
	fs.BoolVar(&loaded, "loaded", defaults.Loaded, "place a faceted stone boulder projectile in the cup/sling (or ballast on ram)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "sRGB `#RRGGBB` timber colour")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "sRGB `#RRGGBB` forged iron colour")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "sRGB `#RRGGBB` stone boulder colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for boulder faceting and timber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	siege.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh catapult takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh catapult needs -o <output.glb>")
		}
		normStyle := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mctpsStyles[normStyle]; ok {
			return mctpsRun(a, set, mctpsArgs{
				style: normStyle, length: length, height: height, armAngle: armAngle, seed: seed, out: outPath, asJSON: asJSON, flags: siege,
			})
		}
		switch normStyle {
		case "mangonel", "trebuchet", "onager", "ram", "warwagon":
		default:
			return clikit.Usagef("-style must be mangonel, trebuchet, onager, ram, warwagon, torsion-onager, iron-mangonel, or firepot, got %q", style)
		}
		for _, name := range mctpsOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style torsion-onager, iron-mangonel, or firepot only", name)
			}
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.5 || length > 50 {
			return clikit.Usagef("-length must be in [0.5, 50], got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.5 || height > 50 {
			return clikit.Usagef("-height must be in [0.5, 50], got %v", height)
		}
		if math.IsNaN(armAngle) || math.IsInf(armAngle, 0) || armAngle < 0 || armAngle > 90 {
			return clikit.Usagef("-arm-angle must be in [0, 90], got %v", armAngle)
		}

		opts := authormeshcatapult.MeshCatapultOptions{
			Style:      normStyle,
			Length:     length,
			Height:     height,
			ArmAngle:   armAngle,
			Loaded:     loaded,
			WoodColor:  woodColor,
			MetalColor: metalColor,
			StoneColor: stoneColor,
			Seed:       seed,
		}

		rep, err := authormeshcatapult.WriteMeshCatapultGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctpResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshcatapult"},
			MeshCatapultReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %.4gx%.4gm, arm=%.4g deg, loaded=%t, %d parts, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Length, rep.Height, rep.ArmAngle, rep.Loaded,
				rep.Parts, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
