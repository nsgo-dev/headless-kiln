package sceneclothedit1

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func (s *Scene) ProbeBakeFailedDiag(objectID, field string, err error) diag.Diagnostic {
	d := diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeProbeBakeFailed,
		Stage:    diag.StageRender,
		File:     s.Path,
		Object:   objectID,
		Message:  fmt.Sprintf("failed to bake %s %q: %v; rendering unbaked", field, objectID, err),
		Fix:      "check the probe's resolution, bounds and scene lighting, or pass -probes off",
	}
	d.Field, d.Line, d.Column = s.Locate(objectID, field)
	return d
}
