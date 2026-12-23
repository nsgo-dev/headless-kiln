package meshan

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshanvilCommand = &clikit.Command{
	Name:    "meshanvil",
	Summary: "Generate procedural RPG blacksmith anvils, stump forge blocks, dwarven runic anvils, stake anvils, and anvil stations with tools",
	Define:  manvDefine,
}

type manvResult struct {
	clikit.Result
	authormeshbathtub.MeshAnvilReport
}

func manvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshAnvilOptions()
	var (
		outPath   string
		style     string
		length    float64
		height    float64
		depth     float64
		tools     bool
		lit       bool
		stand     bool
		hammer    bool
		ironColor string
		faceColor string
		woodColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "anvil `style`: london, continental, dwarven, stump, stake, or one of "+strings.Join(manvfStyleNames, ", ")+", the London-pattern oak-stump, dwarven runic stone-plinth and camp field anvil stations")
	fs.Float64Var(&length, "length", defaults.Length, "overall horn-to-heel anvil length in `metres` (> 0), or 0 for the style default or in [0.2, 20] with "+strings.Join(manvfStyleNames, ", "))
	fs.Float64Var(&height, "height", defaults.Height, "total prop height in `metres` (0 uses 0.35 bare or 0.85 with stand/stump/stake), or 0 for the style default or in [0.2, 20] with "+strings.Join(manvfStyleNames, ", "))
	fs.Float64Var(&depth, "depth", 0, "overall Z `depth` in metres with "+strings.Join(manvfStyleNames, ", ")+" (0 uses style default; else in [0.2, 20])")
	fs.BoolVar(&tools, "tools", manvfDefaultTools, "include cross-peen hammer, iron tongs and forged steel billet on the anvil face with "+strings.Join(manvfStyleNames, ", "))
	fs.BoolVar(&lit, "lit", manvfDefaultLit, "enable glowing red-hot billet and forge ember accents with "+strings.Join(manvfStyleNames, ", "))
	fs.BoolVar(&stand, "stand", defaults.Stand, "mount the anvil on a banded wooden tree-stump stand block")
	fs.BoolVar(&hammer, "hammer", defaults.Hammer, "place a resting blacksmith cross-peen hammer on the anvil face")
	fs.StringVar(&ironColor, "iron-color", defaults.IronColor, "forged iron body sRGB `#rrggbb` colour")
	fs.StringVar(&faceColor, "face-color", defaults.FaceColor, "polished hardened steel top face sRGB `#rrggbb` colour")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber stump and hammer handle sRGB `#rrggbb` colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for subtle organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh anvil takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh anvil needs -o <output.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if v := strings.ToLower(strings.TrimSpace(style)); manvfStyleValues[v] != "" {
			return manvfRun(a, set, manvfArgs{style: v, length: length, depth: depth, height: height, tools: tools, lit: lit, seed: seed, out: outPath, asJSON: asJSON})
		}
		for _, name := range []string{"depth", "tools", "lit"} {
			if set[name] {
				return clikit.Usagef("-%s applies only to -style %s", name, strings.Join(manvfStyleNames, ", "))
			}
		}
		if _, err := authormeshbathtub.ParseMeshAnvilStyle(style); err != nil {
			return clikit.Usagef("%v, or one of %s", err, strings.Join(manvfStyleNames, ", "))
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := authormeshbathtub.MeshAnvilOptions{
			Style:     style,
			Length:    length,
			Height:    height,
			Stand:     stand,
			Hammer:    hammer,
			IronColor: ironColor,
			FaceColor: faceColor,
			WoodColor: woodColor,
			Seed:      seed,
		}

		rep, err := authormeshbathtub.GenerateMeshAnvilGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := manvResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshanvil"},
			MeshAnvilReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fm, stand=%v, hammer=%v, %d verts, %d tris, %d bytes)\n",
				rep.Output, rep.Style, rep.Length, rep.Height, rep.Stand, rep.Hammer,
				rep.Vertices, rep.Triangles, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
