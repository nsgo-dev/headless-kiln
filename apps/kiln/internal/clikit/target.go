package clikit

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TargetSlack is how far past its triangle target, as a share of it, a decimation may stop before it warns: seams and borders hold back every decimator a little.
const TargetSlack = 0.1

// TargetMissed warns that the decimation of the model file kept more than TargetSlack past the target triangles it was asked for, with fix the ways around it the command has, or returns nil.
func TargetMissed(file string, triangles, target int, fix string) *diag.Diagnostic {
	if target <= 0 || float64(triangles) <= float64(target)*(1+TargetSlack) {
		return nil
	}
	return &diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeLODTargetMissed, Stage: diag.StageMesh, File: file,
		Message: fmt.Sprintf("the model kept %d triangles of the %d asked: decimation leaves every separate piece a few triangles and does not move locked edges", triangles, target),
		Fix:     fix,
	}
}
