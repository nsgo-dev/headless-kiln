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
	Summary: "Generate procedural RPG blacksmith anvils, stump forge blocks, dwarven runic anvils, and stake anvils",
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
		stand     bool
		hammer    bool
		ironColor string
		faceColor string
		woodColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "anvil `style`: london, continental, dwarven, stump, or stake")
	fs.Float64Var(&length, "length", defaults.Length, "overall horn-to-heel anvil length in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "total prop height in `metres` (0 uses 0.35 bare or 0.85 with stand/stump/stake)")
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
		if _, err := authormeshbathtub.ParseMeshAnvilStyle(style); err != nil {
			return clikit.Usagef("%v", err)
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
