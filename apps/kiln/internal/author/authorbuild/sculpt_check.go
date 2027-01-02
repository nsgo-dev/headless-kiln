package authorbuild

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// CheckSculpt returns what BuildSculpt would refuse the sculpt file raw, read from path, for before it samples a surface, which takes most of its time.
func CheckSculpt(ctx context.Context, path string, raw []byte, vars scenecore3.Vars) []diag.Diagnostic {
	doc, ds := sceneparams.ParseSculptVars(path, raw, vars)
	if len(ds) > 0 {
		return ds
	}
	if _, err := sceneclothedit2.CompileSculptCtx(ctx, doc, 0); err != nil {
		return sceneclothedit2.SculptErrorDiagnostics(ctx, path, raw, doc, 0, err)
	}
	return nil
}
