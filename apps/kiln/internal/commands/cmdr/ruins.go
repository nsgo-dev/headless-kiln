package cmdr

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

// ruinsCommand generates procedural ancient ruins, broken pillars, arches, obelisks,
// altars, megalith stone circles, collapsed walls, and braziers with optional weathering COLOR_0 masks.
var RuinsCommand = &clikit.Command{
	Name:    "ruins",
	Summary: "Generate procedural ancient ruins, broken pillars, arches, obelisks, altars, stone circles and braziers",
	Define:  defineRuins,
}

type ruinsResult struct {
	clikit.Result
	File      string                `json:"file,omitempty"`
	Bytes     int                   `json:"bytes,omitempty"`
	Meshes    int                   `json:"meshes,omitempty"`
	Materials int                   `json:"materials,omitempty"`
	Stats     *sceneperf.RuinsStats `json:"stats,omitempty"`
}

func defineRuins(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		ruinType   string
		era        string
		damage     float64
		moss       float64
		mossVColor bool
		height     float64
		scale      float64
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&ruinType, "type", sceneperf.DefaultRuinType,
		fmt.Sprintf("ruin `type`: %s", strings.Join(sceneperf.RuinTypes(), ", ")))
	fs.StringVar(&era, "era", sceneperf.DefaultRuinEra,
		fmt.Sprintf("material/era `theme`: %s", strings.Join(sceneperf.RuinEras(), ", ")))
	fs.Float64Var(&damage, "damage", sceneperf.DefaultRuinDamage,
		"ruin breakage, missing blocks, tilt and rubble `amount` (0..1)")
	fs.Float64Var(&moss, "moss", sceneperf.DefaultRuinMoss,
		"upward-facing moss `strength` in the -moss-vcolor mask (0..1)")
	fs.BoolVar(&mossVColor, "moss-vcolor", false,
		"bake a shader mask into COLOR_0 (R=upward moss, G=ground dirt, B=edge wear, A=cavity AO), which viewers multiply into the base color")
	fs.Float64Var(&height, "height", 0,
		"monument base height in `metres` (0 uses type default)")
	fs.Float64Var(&scale, "scale", sceneperf.DefaultRuinScale,
		"uniform scale `factor` (> 0)")
	fs.Int64Var(&seed, "seed", sceneperf.DefaultRuinSeed,
		"deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("ruins takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("ruins needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if scale <= 0 {
			return clikit.Usagef("-scale must be positive, got %v", scale)
		}
		if height < 0 {
			return clikit.Usagef("-height must be non-negative, got %v", height)
		}

		mossSet := false
		fs.Visit(func(f *flag.Flag) { mossSet = mossSet || f.Name == "moss" })
		if mossSet && !mossVColor {
			return clikit.Usagef("-moss is the strength of the moss in the COLOR_0 mask, so it needs -moss-vcolor")
		}

		dmg := damage
		ms := moss
		spec := sceneperf.RuinsSpec{
			Type:       ruinType,
			Era:        era,
			Damage:     &dmg,
			Moss:       &ms,
			Height:     height,
			Scale:      scale,
			Seed:       seed,
			MossVColor: mossVColor,
		}

		builtScene, stats, err := sceneperf.BuildRuins(spec)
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

		doc := ruinsResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "ruins",
				Diagnostics: []diag.Diagnostic{},
			},
			File:      out,
			Bytes:     len(glbBytes),
			Meshes:    report.Meshes,
			Materials: report.Materials,
			Stats:     &stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s %s ruin (damage %.2f, moss %.2f, seed %d, %d verts, %d tris, %d rubble) -> %s (%d bytes)\n",
				stats.Era, stats.Type, stats.Damage, stats.Moss, stats.Seed, stats.Vertices, stats.Triangles, stats.RubbleCount, out, len(glbBytes))
		})
	}
}
