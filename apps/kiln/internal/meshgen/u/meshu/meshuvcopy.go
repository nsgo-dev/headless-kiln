package meshu

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshuvcopyCommand = &clikit.Command{
	Name:    "meshuvcopy",
	Args:    "<input.glb>",
	Summary: "Copy, swap or move TEXCOORD UV channels across primitives in a GLB without modifying binary buffers",
	Define:  muvcpyDefine,
}

type muvcpyResult struct {
	clikit.Result
	authormeshuvcopy.MeshUVCopyReport
}

func muvcpyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshUVCopyOptions()
	var (
		modeStr     string
		fromCh      int
		toCh        int
		onlyMissing bool
		matchStr    string
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&modeStr, "mode", defaults.Mode, "UV channel operation `mode`: copy, swap or move")
	fs.IntVar(&fromCh, "from", defaults.From, "source UV channel `index` in [0, 3] (TEXCOORD_N)")
	fs.IntVar(&toCh, "to", defaults.To, "destination UV channel `index` in [0, 3] (TEXCOORD_N)")
	fs.BoolVar(&onlyMissing, "only-missing", defaults.OnlyMissing, "in copy mode, only populate primitives missing the destination UV channel")
	fs.StringVar(&matchStr, "match", "", "case-insensitive substring `filter` on material names (empty targets all primitives)")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshuvcopy takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshuvcopy needs -o <output.glb>")
		}

		mode, err := authormeshuvcopy.ParseMeshUVCopyMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if fromCh < 0 || fromCh > 3 {
			return clikit.Usagef("-from must be in [0, 3], got %d", fromCh)
		}
		if toCh < 0 || toCh > 3 {
			return clikit.Usagef("-to must be in [0, 3], got %d", toCh)
		}
		if fromCh == toCh {
			return clikit.Usagef("-from and -to must differ (both %d)", fromCh)
		}

		opts := authormeshuvcopy.MeshUVCopyOptions{
			Mode:        mode,
			From:        fromCh,
			To:          toCh,
			OnlyMissing: onlyMissing,
			Match:       matchStr,
		}

		rep, err := authormeshuvcopy.CopyMeshUVGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := muvcpyResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshuvcopy"},
			MeshUVCopyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s TEXCOORD_%d -> TEXCOORD_%d: %d/%d primitives modified, %d skipped)\n",
				rep.Output, rep.Mode, rep.From, rep.To,
				rep.ModifiedPrimitives, rep.TotalPrimitives, rep.SkippedPrimitives)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
