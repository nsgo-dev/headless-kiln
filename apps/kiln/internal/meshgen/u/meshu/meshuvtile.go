package meshu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshuvtileCommand = &clikit.Command{
	Name:    "meshuvtile",
	Args:    "<input.glb>",
	Summary: "Calibrate UV texel density (px/m), apply repeat tiling, or offset UVs into a UDIM tile",
	Define:  muvtlDefine,
}

type muvtlResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshweld.MeshUVTileReport
}

func muvtlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshUVTileOptions()
	var (
		uvChannel          int
		targetTexelDensity float64
		textureSize        int
		repeatU            float64
		repeatV            float64
		udim               int
		match              string
		outPath            string
		asJSON             bool
	)

	fs.IntVar(&uvChannel, "channel", defaults.UVChannel, "UV channel `index`: 0 for TEXCOORD_0 or 1 for TEXCOORD_1")
	fs.Float64Var(&targetTexelDensity, "texel-density", defaults.TargetTexelDensity, "target area-weighted texel density in `px/m` (0 disables)")
	fs.IntVar(&textureSize, "tex-size", defaults.TextureSize, "reference square texture `pixels` for texel density (>= 16)")
	fs.Float64Var(&repeatU, "repeat-u", defaults.RepeatU, "horizontal UV tiling `multiplier` (non-zero)")
	fs.Float64Var(&repeatV, "repeat-v", defaults.RepeatV, "vertical UV tiling `multiplier` (non-zero)")
	fs.IntVar(&udim, "udim", defaults.UDIM, "UDIM tile `number` in 1001..1100 (0 disables)")
	fs.StringVar(&match, "match", defaults.Match, "optional case-insensitive material name `substring` filter")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshuvtile takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshuvtile needs -o <output.glb>")
		}
		if uvChannel != 0 && uvChannel != 1 {
			return clikit.Usagef("-channel must be 0 or 1, got %d", uvChannel)
		}
		if math.IsNaN(targetTexelDensity) || math.IsInf(targetTexelDensity, 0) || targetTexelDensity < 0 {
			return clikit.Usagef("-texel-density must be finite and >= 0, got %v", targetTexelDensity)
		}
		if textureSize < 16 {
			return clikit.Usagef("-tex-size must be >= 16, got %d", textureSize)
		}
		if math.IsNaN(repeatU) || math.IsInf(repeatU, 0) || repeatU == 0 {
			return clikit.Usagef("-repeat-u must be finite and non-zero, got %v", repeatU)
		}
		if math.IsNaN(repeatV) || math.IsInf(repeatV, 0) || repeatV == 0 {
			return clikit.Usagef("-repeat-v must be finite and non-zero, got %v", repeatV)
		}
		if udim != 0 && (udim < 1001 || udim > 1100) {
			return clikit.Usagef("-udim must be 0 or in [1001, 1100], got %d", udim)
		}

		opts := authormeshweld.MeshUVTileOptions{
			UVChannel:          uvChannel,
			TargetTexelDensity: targetTexelDensity,
			TextureSize:        textureSize,
			RepeatU:            repeatU,
			RepeatV:            repeatV,
			UDIM:               udim,
			Match:              match,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshweld.TileMeshUVGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := muvtlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshuvtile"},
			MeshUVTileReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d tris, ch=%d, td=%.4g->%.4g px/m, scale=%.4g, udim=%d, uv=[%.4g,%.4g]..[%.4g,%.4g])\n",
				rep.Output, rep.Vertices, rep.Triangles, rep.UVChannel,
				rep.TexelDensityBefore, rep.TexelDensityAfter, rep.ScaleFactorApplied, rep.UDIM,
				rep.UVMin[0], rep.UVMin[1], rep.UVMax[0], rep.UVMax[1])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
