package authorglb

import (
	"context"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// DraftSculptFindings returns what can be said of the *.sculpt.yaml file at path without its full mesh: the errors kiln sculpt refuses it for, and kiln check's findings that read the sculpt's own shapes at its own resolution. With sc, its draft build, it adds the stray pieces of that coarser surface that lie more than one of its voxels off the main body: a draft only thickens parts, so such a piece is off the finished surface too, while a nearer one may be joined to it and is left to kiln check.
func DraftSculptFindings(ctx context.Context, path string, vars scenecore3.Vars, sc *sceneclothedit1.Scene) ([]diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, ds := sceneparams.ParseSculptVars(path, raw, vars)
	if diag.HasErrors(ds) {
		return ds, nil
	}
	f, err := sceneclothedit2.CompileSculptCtx(ctx, doc, 0)
	if err == nil {
		// A shape that does not compile fails the build, though the draft leaves shapes out.
		_, err = scenestable.CompileSculptShapes(doc, 0, f)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []diag.Diagnostic{scenesculpt.SculptDiagnostic(path, raw, err)}, nil
	}
	thin, err := sceneclothedit2.SculptThinDiagnosticsCtx(ctx, path, raw, f)
	if err != nil {
		return nil, err
	}
	for i := range thin {
		if thin[i].Severity == diag.Warning {
			thin[i].Message += "; kiln check says whether it comes out in one piece"
		}
	}
	ds = append(ds, thin...)
	ds = append(ds, sceneclothedit2.SculptColorBlendDiagnostics(path, raw, f)...)
	ds = append(ds, sceneclothedit2.SculptGroupDiagnostics(path, raw, f)...)
	ds = append(ds, scenevetclinic.SculptDetailDiagnostics(path, raw, f)...)
	if sc == nil {
		return ds, nil
	}
	df, err := sceneoffice.CompileSculptDraftCtx(ctx, doc)
	if err != nil {
		return ds, err
	}
	own, err := scenewrinkle.AnalyzeSculptOwnersCtx(ctx, sc, df, math3d.Mat4Identity(), raw)
	if err != nil {
		return ds, err
	}
	stray := own.Fragments[:0]
	for _, fr := range own.Fragments {
		if grid, _ := df.GridOf(fr.Owner); fr.Gap > grid.InternalVoxel {
			stray = append(stray, fr)
		}
	}
	own.Fragments = stray
	for _, d := range own.Diagnostics(path, raw, df, nil) {
		if d.Code == diag.CodeSculptFragment {
			ds = append(ds, d)
		}
	}
	return ds, nil
}
