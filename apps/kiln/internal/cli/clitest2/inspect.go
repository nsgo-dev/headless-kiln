package clitest2

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func HasCode(ds []diag.Diagnostic, code string) bool {
	return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == code })
}
