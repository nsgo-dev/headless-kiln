package cmdc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// CloudCommand generates procedural stylized and volumetric game sky clouds with soft spherical canopy normals and a sun-lit height / thickness / phase / edge-fade mask in the sceneperf.CloudMaskAttribute vertex attribute (not COLOR_0).
var CloudCommand = &clikit.Command{
	Name:    "cloud",
	Summary: "Generate procedural stylized and volumetric game sky cloud meshes",
	Define:  defineCloud,
}

type cloudResult struct {
	clikit.Result
	File   string `json:"file"`
	Bytes  int    `json:"bytes"`
	Meshes int    `json:"meshes"`
	sceneperf.CloudStats
}

func defineCloud(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		kind        string
		mood        string
		width       float64
		height      float64
		puffCount   int
		detail      int
		normalBlend float64
		stormGlow   bool
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&kind, "type", sceneperf.CloudTypeCumulus, "cloud `type`: cumulus, cirrus, storm-anvil, stylized-puff, floating-ring or cloud-bank")
	fs.StringVar(&mood, "mood", "", "lighting palette `mood`: day, sunset, storm or alien (defaults to storm for storm-anvil, day otherwise)")
	fs.Float64Var(&width, "width", 0, "target cloud width or ring diameter in `metres` (0 uses type default)")
	fs.Float64Var(&height, "height", 0, "target cloud height in `metres` (0 uses type default)")
	fs.IntVar(&puffCount, "puff-count", 0, fmt.Sprintf("number of cloud lobes or ribbons (%d-%d, 0 uses type default)", sceneperf.MinCloudPuffCount, sceneperf.MaxCloudPuffCount))
	fs.IntVar(&detail, "detail", sceneperf.DefaultCloudDetail, fmt.Sprintf("mesh subdivision `level` (%d-%d)", sceneperf.MinCloudDetail, sceneperf.MaxCloudDetail))
	fs.Float64Var(&normalBlend, "normal-blend", sceneperf.DefaultCloudNormalBlend, "blend `weight` toward outward spherical canopy normals (0-1)")
	fs.BoolVar(&stormGlow, "storm-glow", false, "add internal emissive lightning glow veins (for storm-anvil thunderheads)")
	fs.Int64Var(&seed, "seed", sceneperf.DefaultCloudSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required), with the cloud mask (R sun-lit height, G thickness, B phase, A edge fade) in the "+sceneperf.CloudMaskAttribute+" VEC4 attribute instead of COLOR_0, which alpha-blended parts keep as white with the edge fade in alpha")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("cloud takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("cloud needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		nb := normalBlend
		spec := sceneperf.CloudSpec{
			Type:        kind,
			Mood:        mood,
			Width:       width,
			Height:      height,
			PuffCount:   puffCount,
			Detail:      detail,
			NormalBlend: &nb,
			StormGlow:   stormGlow,
			Seed:        seed,
		}
		builtScene, stats, err := sceneperf.BuildCloud(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := cloudResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "cloud",
				Diagnostics: []diag.Diagnostic{},
			},
			File:       out,
			Bytes:      len(glbBytes),
			Meshes:     report.Meshes,
			CloudStats: stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s cloud (%s, seed %d, %d puffs, %d tris, normalBlend=%.2f) -> %s (%d bytes)\n",
				stats.Type, stats.Mood, stats.Seed, stats.PuffCount, stats.Triangles, stats.NormalBlend, out, len(glbBytes))
		})
	}
}
