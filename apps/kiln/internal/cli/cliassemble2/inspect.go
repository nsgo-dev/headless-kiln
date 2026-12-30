package cliassemble2

import (
	"io"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

// finishReport ends inspect and check: with -json it writes doc, whose embedded result is r, as finish does; without it, it writes summary (when set) and then the findings, as diag.Write does, to stdout, since the findings are the command's output. r.Error goes to stderr either way. It returns errReported when any diagnostic is an error or r.Error is set.
func (a *App) FinishReport(asJSON bool, doc any, r *clicore.JSONResult, summary func(io.Writer)) error {
	if a.OnResult != nil {
		a.OnResult(r)
	}
	return a.KitIO().FinishReport(asJSON, doc, r, summary)
}
