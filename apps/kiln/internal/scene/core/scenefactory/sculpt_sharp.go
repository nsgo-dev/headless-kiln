package scenefactory

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SculptSharpDiagnostics is the sculpt-sharp-unused info, on its sharp line, about every sharp primitive no copy of which gated a cell that came out as a feature vertex in the extraction ext: sharp then changes nothing, because the surface near it has no crease or corner the grid can resolve, most often because the primitive joins the solid with a k above 0.
func SculptSharpDiagnostics(file string, data []byte, f *sceneclothedit2.SculptField, ext scenesculpt.SculptExtraction) []diag.Diagnostic {
	var out []diag.Diagnostic
	if len(ext.SharpFeatures) != len(f.Sharp) {
		return nil
	}
	// The copies of a repeated primitive lie next to each other in f.sharp and share the authored key, so each authored primitive is reported once, when none of its copies placed a feature vertex.
	for i := 0; i < len(f.Sharp); {
		end, total := i, 0
		for end < len(f.Sharp) && f.Srcs[f.Sharp[end].Prim] == f.Srcs[f.Sharp[i].Prim] {
			total += ext.SharpFeatures[end]
			end++
		}
		pi := int(f.Sharp[i].Prim)
		i = end
		if total > 0 {
			continue
		}
		cp := &f.Prims[pi]
		// A primitive in a separate group is sampled on its shell's grid, at that grid's voxel, and joins the shell's solid rather than the main one.
		sf, setRes := f.GridOf(pi)
		field := f.Paths[pi] + ".sharp"
		why := "its surface meets no other at an angle and has no edge of its own the grid resolves at this resolution, or a later primitive or group with k above 0 rounds it"
		fix := "raise " + setRes + ", or drop sharp where the shape is meant to be smooth"
		if cp.SeamOnly {
			field = f.Paths[pi] + ".sharpWith"
			why = "its seam with the primitives sharpWith names meets at no angle the grid resolves at this resolution, they do not touch it, or a later primitive or group with k above 0 rounds it"
			fix = "raise " + setRes + ", or check that the primitives sharpWith names meet this one"
		}
		line, col := scenesculpt.SculptFindField(data, field)
		switch {
		case cp.SeamOnly:
		case !sf.StartsFold(pi) && cp.K > 0:
			// sharp does not change k: a primitive that blends into the solid rounds the crease it makes there.
			why = fmt.Sprintf("it joins the solid with k %.3g m (its own k, or the document's smoothness when it sets none), which rounds the crease where it meets it", cp.K)
			fix = "set k: 0 on this primitive for a crisp join, or raise " + setRes
		case cp.Shape == "box" && cp.Round > 2*sf.InternalVoxel:
			why = fmt.Sprintf("its round of %.3g m is %.1f voxels wide, so its edges are rounded rather than creased", cp.Round, cp.Round/sf.InternalVoxel)
			fix = fmt.Sprintf("set round below about 2 voxels (%.3g m) for a crisp edge, or raise %s", 2*sf.InternalVoxel, setRes)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeSculptSharpUnused,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("%s (%s %s) is sharp, but no vertex near it came out on a crease or corner: %s", f.Tag(f.Paths[pi]), cp.Op, cp.Shape, why),
			Fix:      fix,
		})
	}
	return out
}
