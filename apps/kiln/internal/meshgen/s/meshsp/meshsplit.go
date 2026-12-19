package meshsp

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsplitCommand = &clikit.Command{
	Name:    "meshsplit",
	Args:    "<input.glb>",
	Summary: "Split a GLB mesh into separate GLB files by loose parts, material, or submesh",
	Define:  msplModDefine,
}

type msplModResult struct {
	clikit.Result
	authormeshsplit.MeshSplitModReport
}

func msplModDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshsplit.DefaultMeshSplitModOptions()
	var (
		outDir   string
		modeStr  string
		prefix   string
		recenter bool
		minTris  int
		asJSON   bool
	)

	fs.StringVar(&outDir, "out-dir", "", "output `directory` for split GLB files (required)")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "split `mode`: loose, material, or submesh")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "output filename `prefix` (defaults to input filename stem)")
	fs.BoolVar(&recenter, "recenter", defaults.Recenter, "recenter each split part's pivot to X/Z center = 0, Y-min = 0")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "minimum triangle `count` to keep a split part (>= 1)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshsplit takes one input GLB file, got %d arguments", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("meshsplit needs -out-dir <directory>")
		}
		mode, err := authormeshsplit.ParseMeshSplitModMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if minTris < 1 {
			return clikit.Usagef("-min-tris must be >= 1, got %d", minTris)
		}

		opts := authormeshsplit.MeshSplitModOptions{
			Mode:     mode,
			Prefix:   prefix,
			Recenter: recenter,
			MinTris:  minTris,
		}

		rep, err := authormeshsplit.SplitMeshGLB(args[0], outDir, opts)
		if err != nil {
			return err
		}

		doc := msplModResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshsplit"},
			MeshSplitModReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d parts, %d skipped, mode=%s, %d input tris)\n",
				outDir, rep.PartCount, rep.SkippedParts, rep.Mode, rep.InputTriangles)
			for _, p := range rep.Parts {
				fmt.Fprintf(a.Stdout, "  %s (%d tris, %d verts, %d bytes)\n",
					p.Filename, p.Triangles, p.Vertices, p.FileBytes)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
