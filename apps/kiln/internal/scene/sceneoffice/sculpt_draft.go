package sceneoffice

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// CompileSculptDraftCtx validates and compiles doc for fast draft previewing:
// coarser tube spline tessellation, thickness-aware per-surface draft grid
// resolutions, sub-voxel union thickening on coarsened surfaces, and fast
// Surface Nets extraction and painting without sharp QEF or Newton projection.
func CompileSculptDraftCtx(ctx context.Context, doc *scenesculpt.SculptDoc) (*sceneclothedit2.SculptField, error) {
	if doc == nil {
		return sceneclothedit2.CompileSculptCtx(ctx, nil, 0)
	}
	cp := *doc
	cp.Draft = true
	return sceneclothedit2.CompileSculptCtx(ctx, &cp, 0)
}
