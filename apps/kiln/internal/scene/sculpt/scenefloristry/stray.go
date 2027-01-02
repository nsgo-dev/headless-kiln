package scenefloristry

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// strayOver is how far over its target a surface may end before its file is told.
const strayOver = 1.02

// AddStray notes in rep that the surface tag would have lost a part, as scenemeshops.KeepParts found, unless it lost nothing within its budget.
func AddStray(rep *scenesculpt.SculptSurfaces, tag int32, s scenemeshops.Stray) {
	if s.By == 0 || s.Left == 0 && float64(s.Triangles) <= strayOver*float64(s.Target) {
		return
	}
	rep.Strays = append(rep.Strays, scenesculpt.SculptStray{Tag: tag, At: s.At, By: s.By, Left: s.Left, Target: s.Target, Triangles: s.Triangles})
}

// StrayDiagnostics warns, with sculpt-part-lost, of the parts of f that a triangles budget was too small for.
func StrayDiagnostics(file string, data []byte, f *sceneclothedit2.SculptField, strays []scenesculpt.SculptStray) []diag.Diagnostic {
	var notes []scenesculpt.SculptNote
	for k, s := range strays {
		near := f.SurfaceField(s.Tag).NearestPrimitives(s.At, 1)
		if len(near) == 0 {
			continue
		}
		at := fmt.Sprintf("[%.3g, %.3g, %.3g]", s.At[0], s.At[1], s.At[2])
		n := scenesculpt.SculptNote{Src: k, Code: diag.CodeSculptPartLost, Field: near[0].Path, Key: near[0].Path,
			Why: fmt.Sprintf("the budget gives its surface %d triangles, in which it would have lost %.3g mm at %s, so it was given %d", s.Target, 1000*s.By, at, s.Triangles)}
		if s.Left > 0 {
			n.Why = fmt.Sprintf("the budget gives its surface %d triangles, in which it loses %.3g mm at %s", s.Target, 1000*s.Left, at)
		}
		n.Fix = "raise triangles, or make the surface plainer: fewer and larger plates, or plates that lie closer"
		notes = append(notes, n)
	}
	return scenesculpt.NoteDiagnostics(file, data, notes, f.Tag)
}
