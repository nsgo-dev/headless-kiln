package cmdf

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

// fortressCommand generates procedural medieval castle keeps, gatehouses, corner towers,
// curtain walls, barbicans, and full walled citadels.
var FortressCommand = &clikit.Command{
	Name:    "fortress",
	Summary: "Generate procedural medieval castle keeps, gatehouses, towers, curtain walls, barbicans and walled citadels",
	Define:  defineFortress,
}

type fortressResult struct {
	clikit.Result
	File      string                   `json:"file,omitempty"`
	Bytes     int                      `json:"bytes,omitempty"`
	Meshes    int                      `json:"meshes,omitempty"`
	Materials int                      `json:"materials,omitempty"`
	Stats     *sceneperf.FortressStats `json:"stats,omitempty"`
}

func defineFortress(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		piece       string
		theme       string
		size        float64
		wallHeight  float64
		towerHeight float64
		scale       float64
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&piece, "piece", sceneperf.DefaultFortressPiece,
		fmt.Sprintf("fortress `piece`: %s; kiln gen mesh castle makes a whole castle with its size, tower count and colors to set, and kiln gen kit castle its furniture", strings.Join(sceneperf.FortressPieces(), ", ")))
	fs.StringVar(&theme, "theme", sceneperf.DefaultFortressTheme,
		fmt.Sprintf("material `theme`: %s", strings.Join(sceneperf.FortressThemes(), ", ")))
	fs.Float64Var(&size, "size", 0,
		"primary footprint or citadel span in `metres` (0 uses piece default)")
	fs.Float64Var(&wallHeight, "wall-height", 0,
		"curtain wall rampart height in `metres` (0 uses default)")
	fs.Float64Var(&towerHeight, "tower-height", 0,
		"tower or keep height in `metres` (0 uses piece default)")
	fs.Float64Var(&scale, "scale", sceneperf.DefaultFortressScale,
		"uniform scale `factor` (> 0)")
	fs.Int64Var(&seed, "seed", sceneperf.DefaultFortressSeed,
		"deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("fortress takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("fortress needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if scale <= 0 {
			return clikit.Usagef("-scale must be positive, got %v", scale)
		}
		if size < 0 {
			return clikit.Usagef("-size must be non-negative, got %v", size)
		}
		if wallHeight < 0 {
			return clikit.Usagef("-wall-height must be non-negative, got %v", wallHeight)
		}
		if towerHeight < 0 {
			return clikit.Usagef("-tower-height must be non-negative, got %v", towerHeight)
		}

		spec := sceneperf.FortressSpec{
			Piece:       piece,
			Theme:       theme,
			Size:        size,
			WallHeight:  wallHeight,
			TowerHeight: towerHeight,
			Scale:       scale,
			Seed:        seed,
		}

		builtScene, stats, err := sceneperf.BuildFortress(spec)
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

		doc := fortressResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "fortress",
				Diagnostics: []diag.Diagnostic{},
			},
			File:      out,
			Bytes:     len(glbBytes),
			Meshes:    report.Meshes,
			Materials: report.Materials,
			Stats:     &stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s %s (seed %d, %d verts, %d tris, %d mats) -> %s (%d bytes)\n",
				stats.Theme, stats.Piece, stats.Seed, stats.Vertices, stats.Triangles, len(stats.Materials), out, len(glbBytes))
		})
	}
}
