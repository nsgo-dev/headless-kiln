package scenecore4

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// WrappedModelDiagnostics rewrites the diagnostics of a scene kiln wrote around one model file at wrapperPath so they name the user's model instead of a scene file that does not exist: each one placed in the wrapper takes modelPath as its file, with no line, column or field, and the object-skipped note, which only says the wrapper's one object was left out, is dropped.
func WrappedModelDiagnostics(wrapperPath, modelPath string, ds []diag.Diagnostic) []diag.Diagnostic {
	out := ds[:0:0]
	for _, d := range ds {
		if d.Code == diag.CodeObjectSkipped {
			continue
		}
		if d.File == wrapperPath {
			d.File, d.Line, d.Column, d.Field = modelPath, 0, 0, ""
		}
		out = append(out, d)
	}
	return out
}
