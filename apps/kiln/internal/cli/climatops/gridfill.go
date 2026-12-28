package climatops

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var GridfillCommand = &cliassemble2.Command{
	Name:    "gridfill",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Fill open boundary loops with quad grids (Blender Grid Fill: span, offset)",
	Define:  gfillDefine,
}

type GfillResult struct {
	clicore.JSONResult
	Sidecars []string `json:"sidecars,omitempty"`
	authormeshcolorbake.GridFillReport
}

func gfillDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshcolorbake.DefaultGridFillOptions()
	var (
		span    int
		offset  int
		loop    int
		outPath string
		asJSON  bool
	)
	fs.IntVar(&span, "span", defaults.Span, "grid columns `N`; rows are loop vertices/2 - N (0 = fit the loop's corners)")
	fs.IntVar(&offset, "offset", defaults.Offset, "rotate the first grid corner by `N` loop vertices")
	fs.IntVar(&loop, "loop", defaults.Loop, "fill only open boundary loop `index` in detection order (-1 = every loop)")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("gridfill takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("gridfill needs -o <output.glb>")
		}
		if span < 0 {
			return clicore.Usagef("-span must be >= 0, got %d", span)
		}
		if loop < -1 {
			return clicore.Usagef("-loop must be -1 or a loop index, got %d", loop)
		}

		model, err := a.KitIO().ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authormeshcolorbake.GridFillGLB(args[0], model.GLB, authormeshcolorbake.GridFillOptions{Span: span, Offset: offset, Loop: loop})
		if err != nil {
			return err
		}
		rep.Output = model.Path
		doc := GfillResult{
			JSONResult:     clicore.JSONResult{Version: clicore.JsonVersion, Command: "gridfill", Diagnostics: rep.Warnings},
			GridFillReport: rep,
		}
		if err := model.Save(&doc.JSONResult); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d of %d loops filled, +%d quads, %d->%d tris)\n",
				rep.Output, rep.FilledLoops, rep.DetectedLoops, rep.AddedQuads, rep.InputTriangles, rep.OutputTriangles)
			for _, l := range rep.Loops {
				fmt.Fprintf(a.Stdout, "  loop %d: %d verts, %dx%d grid, offset %d\n", l.Index, l.Vertices, l.Span, l.Rows, l.Offset)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
