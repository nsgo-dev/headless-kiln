package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshcolorbake"
	"strings"
)

var gridfillCommand = &command{
	name:    "gridfill",
	args:    "<input.glb>",
	summary: "Fill open boundary loops with quad grids (Blender Grid Fill: span, offset)",
	define:  gfillDefine,
}

type gfillResult struct {
	result
	authormeshcolorbake.GridFillReport
}

func gfillDefine(a *app, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("gridfill takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("gridfill needs -o <output.glb>")
		}
		if span < 0 {
			return usagef("-span must be >= 0, got %d", span)
		}
		if loop < -1 {
			return usagef("-loop must be -1 or a loop index, got %d", loop)
		}

		rep, err := authormeshcolorbake.GridFillGLB(args[0], outPath, authormeshcolorbake.GridFillOptions{Span: span, Offset: offset, Loop: loop})
		if err != nil {
			return err
		}
		doc := gfillResult{
			result:         result{Version: jsonVersion, Command: "gridfill"},
			GridFillReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d of %d loops filled, +%d quads, %d->%d tris)\n",
				rep.Output, rep.FilledLoops, rep.DetectedLoops, rep.AddedQuads, rep.InputTriangles, rep.OutputTriangles)
			for _, l := range rep.Loops {
				fmt.Fprintf(a.stdout, "  loop %d: %d verts, %dx%d grid, offset %d\n", l.Index, l.Vertices, l.Span, l.Rows, l.Offset)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
