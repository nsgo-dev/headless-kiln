package clitest2

import (
	"slices"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

func HasCode(ds []diag.Diagnostic, code string) bool {
	return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == code })
}
