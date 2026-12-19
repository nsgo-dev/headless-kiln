package cmdr

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// ruinsCommand generates procedural ancient ruins, broken pillars, arches, obelisks,
// altars, megalith stone circles, collapsed walls, and braziers with weathered COLOR_0 masks.
var RuinsCommand = &clikit.Command{
	Name:    "ruins",
	Summary: "Generate procedural ancient ruins, broken pillars, arches, obelisks, altars, stone circles and braziers",
	Define:  defineRuins,
}

type ruinsResult struct {
	clikit.Result
	File      string            `json:"file,omitempty"`
	Bytes     int               `json:"bytes,omitempty"`
	Meshes    int               `json:"meshes,omitempty"`
	Materials int               `json:"materials,omitempty"`
	Stats     *scene.RuinsStats `json:"stats,omitempty"`
}

func defineRuins(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		ruinType string
		era      string
		damage   float64
		moss     float64
		height   float64
		scale    float64
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&ruinType, "type", scene.DefaultRuinType,
		fmt.Sprintf("ruin `type`: %s", strings.Join(scene.RuinTypes(), ", ")))
	fs.StringVar(&era, "era", scene.DefaultRuinEra,
		fmt.Sprintf("material/era `theme`: %s", strings.Join(scene.RuinEras(), ", ")))
	fs.Float64Var(&damage, "damage", scene.DefaultRuinDamage,
		"ruin breakage, missing blocks, tilt and rubble `amount` (0..1)")
	fs.Float64Var(&moss, "moss", scene.DefaultRuinMoss,
		"baked COLOR_0 upward-facing moss `strength` (0..1; R=moss, G=ground dirt, B=edge wear, A=cavity AO)")
	fs.Float64Var(&height, "height", 0,
		"monument base height in `metres` (0 uses type default)")
	fs.Float64Var(&scale, "scale", scene.DefaultRuinScale,
		"uniform scale `factor` (> 0)")
	fs.Int64Var(&seed, "seed", scene.DefaultRuinSeed,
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

		dmg := damage
		ms := moss
		spec := scene.RuinsSpec{
			Type:   ruinType,
			Era:    era,
			Damage: &dmg,
			Moss:   &ms,
			Height: height,
			Scale:  scale,
			Seed:   seed,
		}

		builtScene, stats, err := scene.BuildRuins(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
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
