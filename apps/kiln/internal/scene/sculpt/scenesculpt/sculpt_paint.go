package scenesculpt

import (
	"cmp"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// SculptMaterialUse is one material a painted sculpt uses and how many of its triangles it covers.
type SculptMaterialUse struct {
	Name      string `json:"name"`
	Triangles int    `json:"triangles"`
}

// SculptPaint reports how PaintSculpt coloured and split a sculpt.
type SculptPaint struct {
	// Materials lists the materials the mesh uses in the sculpt file's order (the document's own material, named SculptDefaultMaterialName, first), one per part when the part was split.
	Materials []SculptMaterialUse
	// VertexColors reports whether the parts carry blended per-vertex colours, which happens when the primitives' colours differ.
	VertexColors bool
	// GLBMaterialNames names each part's glTF material "<object>_<material>", or is nil when the sculpt declares no materials and the exporter's own names stand, or when the part was not split. MergeSculptMaterials renames the parts it merges.
	GLBMaterialNames []string
	// Paints lists every paint primitive in file order with the final vertices it colours.
	Paints []SculptPaintUse
}

// SculptPaintUse is one paint primitive (op: paint) and how many of the final mesh's vertices it takes a share of, before later primitives paint over it.
type SculptPaintUse struct {
	// Primitive is the primitive's index in the file's primitives list, and Field its field path, "primitives[i]", or "primitives[i]#j" for copy j of a repeated paint, followed by its name in brackets when it has one, "primitives[i](name)".
	Primitive int    `json:"primitive"`
	Field     string `json:"field"`
	Vertices  int    `json:"vertices"`
	// tag is Field with the label sculptTag derives for a paint without a name, which its diagnostic prints.
	Tag string `json:"-" yaml:"-" xml:"-"`
}

// SculptPaintDiagnostics warns, with sculpt-paint-unused on the primitive's line, about every paint primitive PaintSculpt found colouring no vertex of the final mesh: its shape misses the surface, or lies wholly inside the solid deeper than half its colorBlend.
func SculptPaintDiagnostics(file string, data []byte, paint SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, pu := range paint.Paints {
		if pu.Vertices > 0 {
			continue
		}
		field := sculptLabelRE.ReplaceAllString(pu.Field, "")
		line, col := SculptFindField(data, field)
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptPaintUnused,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("%s (op: paint) colours no vertex of the mesh: its shape misses the surface, or lies inside the solid deeper than half its colorBlend", cmp.Or(pu.Tag, pu.Field)),
			Fix:      "move or grow the shape so it crosses the surface, or widen its colorBlend",
		})
	}
	return out
}

// subMesh copies the triangles of m whose triMat entry is mat into a new mesh, with the vertices they reference (and their normals, UVs, second UVs, tangents, mesh colours and the vertex colours vc) renumbered in first-use order.
func SubMesh(m render3d.Mesh, vc []math3d.Vec4, triMat []int, mat int) (render3d.Mesh, []math3d.Vec4) {
	n := len(m.Positions)
	remap := make([]int32, n)
	for i := range remap {
		remap[i] = -1
	}
	var out render3d.Mesh
	var outVC []math3d.Vec4
	for t, tm := range triMat {
		if tm != mat {
			continue
		}
		for k := range 3 {
			src := m.Indices[3*t+k]
			if remap[src] < 0 {
				remap[src] = int32(len(out.Positions))
				out.Positions = append(out.Positions, m.Positions[src])
				if len(m.Normals) == n {
					out.Normals = append(out.Normals, m.Normals[src])
				}
				if len(m.UVs) == n {
					out.UVs = append(out.UVs, m.UVs[src])
				}
				if len(m.UV2s) == n {
					out.UV2s = append(out.UV2s, m.UV2s[src])
				}
				if len(m.Tangents) == n {
					out.Tangents = append(out.Tangents, m.Tangents[src])
				}
				if len(m.Colors) == n {
					out.Colors = append(out.Colors, m.Colors[src])
				}
				if len(vc) == n {
					outVC = append(outVC, vc[src])
				}
			}
			out.Indices = append(out.Indices, uint32(remap[src]))
		}
	}
	return out, outVC
}

// subTags is the surface tags of the vertices subMesh keeps for mat, in the order it numbers them.
func SubTags(tags []int32, indices []uint32, triMat []int, mat int) []int32 {
	seen := make([]bool, len(tags))
	var out []int32
	for t, tm := range triMat {
		if tm != mat {
			continue
		}
		for k := range 3 {
			if src := indices[3*t+k]; !seen[src] {
				seen[src] = true
				out = append(out, tags[src])
			}
		}
	}
	return out
}
