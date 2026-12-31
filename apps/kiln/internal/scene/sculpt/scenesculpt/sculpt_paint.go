package scenesculpt

import (
	"cmp"
	"fmt"
	"math"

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
	// Textured reports whether the colours are baked into a texture, which shows a paint that falls between the vertices too.
	Textured bool
}

// SculptPaintUse is one paint primitive (op: paint) and how many of the final mesh's vertices it takes a share of, before later primitives paint over it.
type SculptPaintUse struct {
	// Primitive is the primitive's index in the file's primitives list, and Field its field path, "primitives[i]", or "primitives[i]#j" for copy j of a repeated paint, followed by its name in brackets when it has one, "primitives[i](name)".
	Primitive int    `json:"primitive"`
	Field     string `json:"field"`
	Vertices  int    `json:"vertices"`
	// Moved is the farthest the build moved any part of the paint to lay it on the surface, in metres.
	Moved float64 `json:"moved,omitempty"`
	// OnSurface reports whether the paint colours any of the surface, on a vertex or between them, and Away, when it does not, how far the middle of it lies from the nearest surface, below 0 inside the solid.
	OnSurface bool    `json:"-" yaml:"-" xml:"-"`
	Away      float64 `json:"-" yaml:"-" xml:"-"`
	// Painted is the share of a line's length that colours a surface, Broken whether it breaks between two places that do, and Reach how far the build looked for one; Reach is 0 for a paint that is no line or keeps its place.
	Painted float64 `json:"-" yaml:"-" xml:"-"`
	Broken  bool    `json:"-" yaml:"-" xml:"-"`
	Reach   float64 `json:"-" yaml:"-" xml:"-"`
	// tag is Field with the label sculptTag derives for a paint without a name, which its diagnostic prints.
	Tag string `json:"-" yaml:"-" xml:"-"`
}

// sculptPaintOver is the share of a painted line's length that may miss every surface before SculptPaintDiagnostics says so, since a stroke whose tip runs a little past an edge is meant to, and sculptPaintBreak the share that may when it breaks the line in two.
const (
	sculptPaintOver  = 0.1
	sculptPaintBreak = 0.01
)

// SculptPaintDiagnostics warns, on the primitive's line, about every paint primitive that shows less than its author wrote: with sculpt-paint-unused when it colours nothing, because its shape misses the surface or lies inside the solid deeper than half its colorBlend, or because it falls between the vertices of a mesh whose colours no texture carries, and with sculpt-paint-gap when part of a line is too far from every surface to be laid on one.
func SculptPaintDiagnostics(file string, data []byte, paint SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, pu := range paint.Paints {
		code := diag.CodeSculptPaintUnused
		var msg, fix string
		switch name := cmp.Or(pu.Tag, pu.Field); {
		case !pu.OnSurface:
			where := fmt.Sprintf("the middle of its shape lies %.2g m outside the nearest surface", pu.Away)
			if pu.Away < 0 {
				where = fmt.Sprintf("its shape lies inside the solid, %.2g m deep at its middle, deeper than half its colorBlend", -pu.Away)
			} else if math.IsInf(pu.Away, 1) {
				where = "no surface stands before it in the file"
			}
			msg = fmt.Sprintf("%s (op: paint) colours nothing: %s", name, where)
			fix = "move or grow the shape so it crosses the surface, or widen its colorBlend"
		case pu.Vertices == 0 && !paint.Textured:
			msg = fmt.Sprintf("%s (op: paint) falls between the mesh's vertices, which alone carry the colours here, so it does not show", name)
			fix = "bake the colours into a texture (-color-texture auto with a .glb, .fbx, .dae or USD output), or keep more triangles"
		case pu.Reach > 0 && (pu.Painted < 1-sculptPaintOver || pu.Broken && pu.Painted < 1-sculptPaintBreak):
			code = diag.CodeSculptPaintGap
			what := ""
			if pu.Broken {
				what = " and breaks in between"
			}
			msg = fmt.Sprintf("%s (op: paint) colours only %.0f%% of its length%s: the rest lies more than %.2g m from the surface, too far to be laid on it", name, 100*pu.Painted, what, pu.Reach)
			fix = "move the line's points nearer the surface, or write snap: false on it when it is meant to run off"
		default:
			continue
		}
		field := sculptLabelRE.ReplaceAllString(pu.Field, "")
		line, col := SculptFindField(data, field)
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     code,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  msg,
			Fix:      fix,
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
