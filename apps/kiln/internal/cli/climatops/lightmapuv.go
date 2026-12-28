package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LightmapuvCommand = &cliassemble2.Command{
	Name:    "lightmapuv",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Generate strictly non-overlapping, gutter-padded, texel-proportional TEXCOORD_1 (UV2) lightmap coordinates while keeping TEXCOORD_0 untouched",
	Define:  defineLightmapUV,
}

type LightmapuvResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	authormeshbook.LightmapUVReport
}

func defineLightmapUV(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		resolution int
		margin     int
		angle      float64
		overwrite  bool
		channel    int
		out        string
		asJSON     bool
	)

	fs.IntVar(&resolution, "resolution", authormeshbook.DefaultLightmapUVResolution, "target lightmap atlas `pixels` per side (8-16384)")
	fs.IntVar(&margin, "margin", authormeshbook.DefaultLightmapUVMarginPx, "bilinear gutter in `texels` at -resolution that no chart samples between any two charts, as kiln meshuvcheck -min-gutter-px measures it (>= 0)")
	fs.Float64Var(&angle, "angle", authormeshbook.DefaultLightmapUVAngleDeg, "normal angle threshold in `degrees` in (0, 90) for planar chart partitioning")
	fs.BoolVar(&overwrite, "overwrite", true, "overwrite existing lightmap coordinates (set false to skip primitives that already have the -channel)")
	fs.IntVar(&channel, "channel", 1, "UV `channel` to write: 1 (TEXCOORD_1, keeping TEXCOORD_0) or 0 (TEXCOORD_0, keeping TEXCOORD_1)")
	fs.StringVar(&out, "o", "", "output GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lightmapuv takes one input GLB file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("lightmapuv requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if resolution < 8 || resolution > 16384 {
			return clicore.Usagef("-resolution must be between 8 and 16384, got %d", resolution)
		}
		if margin < 0 || margin*2 >= resolution {
			return clicore.Usagef("-margin must be in [0, %d) for %dpx resolution, got %d", resolution/2, resolution, margin)
		}
		if math.IsNaN(angle) || math.IsInf(angle, 0) || angle <= 0 || angle >= 90 {
			return clicore.Usagef("-angle must be in (0, 90) degrees, got %v", angle)
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
		}

		inputPath := args[0]
		sc, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && sc == nil {
			return err
		}
		doc := LightmapuvResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lightmapuv", Diagnostics: ds},
			Input:      inputPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		opts := authormeshbook.LightmapUVOptions{
			Resolution: resolution,
			MarginPx:   margin,
			HasMargin:  true,
			AngleDeg:   angle,
			Overwrite:  overwrite,
			UV0:        channel == 0,
		}
		rep, err := authormeshbook.GenerateLightmapUV2(sc.Built, opts)
		if err != nil {
			return err
		}

		var modelAnims []scenemodel.GLBAnimation
		if modelClips, err := scenefbx.ModelClips(sc.Built, 30); err == nil {
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return fmt.Errorf("lightmapuv export: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.LightmapUVReport = rep

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (TEXCOORD_%d charts=%d enlarged=%d res=%dpx margin=%dpx angle=%.1fdeg coverage=%.1f%% density=%.1fpx/m minGap=%.2fpx verts %d->%d tris=%d, %d bytes)\n",
				out,
				rep.Channel, rep.Charts, rep.EnlargedCharts, rep.Resolution, rep.MarginPx, rep.AngleDeg,
				rep.Coverage*100, rep.TexelDensity, rep.MinChartTexelGapPx,
				rep.VerticesBefore, rep.VerticesAfter, rep.Triangles,
				len(outBytes),
			)
			if rep.SubTexelCharts > 0 {
				fmt.Fprintf(a.Stdout, "%d charts are under a texel: %dpx has no room for a texel and a %dpx gutter per chart; raise -resolution or lower -margin\n", rep.SubTexelCharts, rep.Resolution, rep.MarginPx)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
