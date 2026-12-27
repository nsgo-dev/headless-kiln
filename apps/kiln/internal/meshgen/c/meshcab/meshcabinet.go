package meshcab

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcatapult"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcabinetCommand = &clikit.Command{
	Name:    "meshcabinet",
	Summary: "Generate procedural wardrobe, locker, filing cabinet, apothecary chest, and cupboard GLBs",
	Define:  mcbnDefine,
}

type mcbnResult struct {
	clikit.Result
	authormeshcatapult.MeshCabinetReport
}

func mcbnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcatapult.DefaultMeshCabinetOptions()
	var (
		outPath     string
		style       string
		width       float64
		depth       float64
		height      float64
		openAngle   float64
		bodyColor   string
		trimColor   string
		handleColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "cabinet `style`: wardrobe, locker, filing, apothecary, or cupboard; kiln gen mesh wardrobe is the full version of wardrobe, kiln gen mesh seedcabinet of apothecary and kiln gen mesh filecabinet of filing; kiln gen mesh locker is the full version of locker")
	fs.Float64Var(&width, "width", defaults.Width, "override overall `width` in meters (0 uses style default, else 0.05..50)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "override overall `depth` in meters (0 uses style default, else 0.05..50)")
	fs.Float64Var(&height, "height", defaults.Height, "override overall `height` in meters (0 uses style default, else 0.05..50)")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "door swing `angle` in degrees (0..120), or drawer pull-out on filing/apothecary")
	fs.StringVar(&bodyColor, "body-color", "", "override body wood/steel `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "override trim/molding/countertop `color` in #RRGGBB hex")
	fs.StringVar(&handleColor, "handle-color", "", "override metallic handles/hinges `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle geometry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cabinet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cabinet needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wardrobe", "locker", "filing", "apothecary", "cupboard":
		default:
			return clikit.Usagef("-style must be wardrobe, locker, filing, apothecary, or cupboard, got %q", style)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < 0.05 || width > 50) {
			return clikit.Usagef("-width must be 0 or in [0.05, 50], got %v", width)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.05 || depth > 50) {
			return clikit.Usagef("-depth must be 0 or in [0.05, 50], got %v", depth)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < 0.05 || height > 50) {
			return clikit.Usagef("-height must be 0 or in [0.05, 50], got %v", height)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 120 {
			return clikit.Usagef("-open-angle must be in [0, 120], got %v", openAngle)
		}

		opts := authormeshcatapult.MeshCabinetOptions{
			Style:       style,
			Width:       width,
			Depth:       depth,
			Height:      height,
			OpenAngle:   openAngle,
			BodyColor:   bodyColor,
			TrimColor:   trimColor,
			HandleColor: handleColor,
			Seed:        seed,
		}

		rep, err := authormeshcatapult.WriteMeshCabinetGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcbnResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshcabinet"},
			MeshCabinetReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.1fdeg, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.OpenAngle, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
