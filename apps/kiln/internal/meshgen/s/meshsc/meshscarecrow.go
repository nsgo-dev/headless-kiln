package meshsc

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshscarecrowCommand = &clikit.Command{
	Name:    "meshscarecrow",
	Summary: "Generate grounded scarecrow, training dummy, armor stand, and archery target GLBs",
	Define:  mscrwDefine,
}

type mscrwResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshScarecrowReport
}

func mscrwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshScarecrowOptions()
	var (
		outPath     string
		style       string
		height      float64
		hat         bool
		glow        bool
		woodColor   string
		clothColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "prop `style`: farm, pumpkin, dummy, armorstand, or archery; kiln gen mesh archery is the full version of archery and kiln gen mesh armorstand of armorstand")
	fs.Float64Var(&height, "height", defaults.Height, "overall prop `height` in meters (> 0)")
	fs.BoolVar(&hat, "hat", true, "add wide-brimmed pointed hat (default true for farm and pumpkin)")
	fs.BoolVar(&glow, "lit", false, "illuminate carved jack-o'-lantern eyes and mouth (default true for pumpkin)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber material base `color` in #RRGGBB hex")
	fs.StringVar(&clothColor, "cloth-color", defaults.ClothColor, "cloth or straw material base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent material base `color` in #RRGGBB hex (default depends on style)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic lean and straw variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh scarecrow takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh scarecrow needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "farm", "pumpkin", "dummy", "armorstand", "archery":
		default:
			return clikit.Usagef("-style must be farm, pumpkin, dummy, armorstand, or archery, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		var hatSet, glowSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "hat":
				hatSet = true
			case "lit":
				glowSet = true
			}
		})
		if !hatSet {
			hat = style == "farm" || style == "pumpkin"
		}
		if !glowSet {
			glow = style == "pumpkin"
		}

		opts := authormeshshrinkwrap.MeshScarecrowOptions{
			Style:       style,
			Height:      height,
			Hat:         hat,
			Glow:        glow,
			WoodColor:   woodColor,
			ClothColor:  clothColor,
			AccentColor: accentColor,
			Seed:        seed,
		}
		rep, err := authormeshshrinkwrap.WriteMeshScarecrowGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mscrwResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshscarecrow"},
			MeshScarecrowReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, hat=%v, glow=%v, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Hat, rep.Glow, rep.Seed,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
