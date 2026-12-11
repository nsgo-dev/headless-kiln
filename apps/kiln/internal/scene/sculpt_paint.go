package scene

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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
	tag string
}

// paintCoverage counts, for every paint primitive, the vertices of positions (in the mesh's space, which inv maps back to sculpt space) where its own share, paintShare over its colorBlend, is above 0.
func (f *SculptField) paintCoverage(positions []math3d.Vec3, inv math3d.Mat4) []SculptPaintUse {
	var out []SculptPaintUse
	for i := range f.prims {
		cp := &f.prims[i]
		if cp.op != "paint" {
			continue
		}
		n := 0
		for _, v := range positions {
			q := inv.TransformPoint(v)
			dp, _ := f.primDistance(i, float64(q.X), float64(q.Y), float64(q.Z))
			if paintShare(dp, cp.cb) > 0 {
				n++
			}
		}
		out = append(out, SculptPaintUse{Primitive: f.srcs[i], Field: f.label(f.paths[i]), Vertices: n, tag: f.tag(f.paths[i])})
	}
	return out
}

// SculptPaintDiagnostics warns, with sculpt-paint-unused on the primitive's line, about every paint primitive PaintSculpt found colouring no vertex of the final mesh: its shape misses the surface, or lies wholly inside the solid deeper than half its colorBlend.
func SculptPaintDiagnostics(file string, data []byte, paint SculptPaint) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, pu := range paint.Paints {
		if pu.Vertices > 0 {
			continue
		}
		field := sculptLabelRE.ReplaceAllString(pu.Field, "")
		line, col := sculptFindField(data, field)
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptPaintUnused,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("%s (op: paint) colours no vertex of the mesh: its shape misses the surface, or lies inside the solid deeper than half its colorBlend", cmp.Or(pu.tag, pu.Field)),
			Fix:      "move or grow the shape so it crosses the surface, or widen its colorBlend",
		})
	}
	return out
}

// hasPaint reports whether any primitive is a paint (op: paint).
func (f *SculptField) hasPaint() bool {
	for i := range f.prims {
		if f.prims[i].op == "paint" {
			return true
		}
	}
	return false
}

// usedMaterials returns the indices of the materials painting primitives use, in material list order.
func (f *SculptField) usedMaterials() []int {
	seen := make([]bool, len(f.materials))
	for i := range f.prims {
		if f.prims[i].paints {
			seen[f.prims[i].mat] = true
		}
	}
	var used []int
	for m, ok := range seen {
		if ok {
			used = append(used, m)
		}
	}
	return used
}

// uniformColor returns the colour every painting primitive shares, or false when they differ.
func (f *SculptField) uniformColor() (math3d.Vec4, bool) {
	var c math3d.Vec4
	first := true
	for i := range f.prims {
		if !f.prims[i].paints {
			continue
		}
		if t := f.prims[i].tube; (t != nil && t.colors != nil) || f.prims[i].trim != nil {
			return math3d.Vec4{}, false
		}
		if first {
			c, first = f.prims[i].color, false
			continue
		}
		if f.prims[i].color != c {
			return math3d.Vec4{}, false
		}
	}
	return c, true
}

// BaseMaterial is the material the sculpt's single extracted part starts with: the first material its primitives use, with their shared colour as the base colour, or white when the colours differ and PaintSculpt will add vertex colours for glTF to multiply it by.
func (f *SculptField) BaseMaterial() scenemodel.Material {
	mat := f.materials[f.usedMaterials()[0]].mat
	if c, ok := f.uniformColor(); ok {
		mat.BaseColor = withAlpha(c, mat.BaseColor)
	} else {
		mat.BaseColor = withAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, mat.BaseColor)
	}
	return mat
}

// PaintSculpt colours and splits the single part of sc, a sculpt wrapped by WrapSculptAsScene whose mesh modifiers have already run, and toWorld the transform those modifiers applied from sculpt space (MeshProcessReport.Transform). It runs after the modifiers because smoothing, decimation and unwrapping move and re-create vertices. When the primitives' colours differ, every vertex gets the colours blended by SculptField.Blend at its sculpt-space position and the material's base colour becomes white. When the primitives use more than one material, each triangle goes to the material with the most blend weight at its centroid (ties to the earlier material), from the same colorBlend weights as the colours, so a material boundary follows triangle edges, and with split the part is split into one part per used material, in material list order. Without split (for formats such as .obj and .stl that carry no materials, where splitting would write every seam vertex once per part and leave the file open along the seams) the part stays one mesh with the first used material, and Materials still reports each material's triangle count. A sculpt with one colour and one material is left as it is. A sculpt with separate shells must come from BuildSculptShellScene: PaintSculpt takes the surface tags out of its vertex colours, and colours each vertex, and assigns each triangle its material, on the field of the surface it came from.
func PaintSculpt(sc *Scene, f *SculptField, toWorld math3d.Mat4, split bool) (SculptPaint, error) {
	return PaintSculptCtx(context.Background(), sc, f, toWorld, split)
}

// PaintSculptCtx is PaintSculpt that stops promptly when ctx is cancelled.
func PaintSculptCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4, split bool) (SculptPaint, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SculptPaint{}, err
	}
	var out SculptPaint
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		return out, errors.New("sculpt paint: expected one drawable with one part")
	}
	if err := takeShellTags(sc, f); err != nil {
		return out, err
	}
	b := sc.Built
	d := b.Drawables[0]
	p := &d.Parts[0]
	inv, invertible := toWorld.Inverse()
	if f.hasPaint() && !f.draft {
		if !invertible {
			return out, errors.New("sculpt paint: the mesh transform is not invertible")
		}
		out.Paints = f.paintCoverage(p.Mesh.Positions, inv)
	}
	// The part starts with BaseMaterial, whose base colour is already the shared colour or white.
	used := f.usedMaterials()
	_, uniform := f.uniformColor()
	tris := len(p.Mesh.Indices) / 3
	declared := len(f.materials) > 1
	finish := func(mats []int, counts []int) (SculptPaint, error) {
		for k, m := range mats {
			out.Materials = append(out.Materials, SculptMaterialUse{Name: f.materials[m].name, Triangles: counts[k]})
			if declared {
				out.GLBMaterialNames = append(out.GLBMaterialNames, d.Object+"_"+f.materials[m].name)
			}
		}
		return out, nil
	}
	if uniform && len(used) == 1 {
		return finish(used, []int{tris})
	}

	if !invertible {
		return out, errors.New("sculpt paint: the mesh transform is not invertible")
	}

	var triMat []int
	if f.draft {
		// Draft painting evaluates each vertex once with brick-pruned colorBound
		// candidate lists and assigns each triangle's material from its three
		// vertices' best materials, avoiding full-field centroid evaluations.
		var keeps sync.Map
		keepAt := func(key [4]int64) *sculptKeep {
			if k, ok := keeps.Load(key); ok {
				return k.(*sculptKeep)
			}
			sf := f.surfaceField(int32(key[3]))
			brickSide := sculptBrick * sf.voxel
			reach := (sculptBrickReach*math.Sqrt(3) + 0.01) * sf.voxel
			var c [3]float64
			for a := range 3 {
				c[a] = sf.minB[a] + (float64(key[a])+0.5)*brickSide
			}
			k := &sculptKeep{}
			sf.colorBound(c[0], c[1], c[2], reach, k)
			actual, _ := keeps.LoadOrStore(key, k)
			return actual.(*sculptKeep)
		}
		var vc []math3d.Vec4
		if !uniform {
			vc = make([]math3d.Vec4, len(p.Mesh.Positions))
		}
		var vertMat []int
		if len(used) > 1 {
			vertMat = make([]int, len(p.Mesh.Positions))
		}
		if err := parallelChunksCtx(ctx, len(p.Mesh.Positions), func(lo, hi int) {
			w := make([]float64, len(f.prims))
			var matW []float64
			if len(used) > 1 {
				matW = make([]float64, len(f.materials))
			}
			var lastKey [4]int64
			var keep *sculptKeep
			for vi := lo; vi < hi; vi++ {
				if (vi&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(p.Mesh.Positions[vi])
				sx, sy, sz := float64(q.X), float64(q.Y), float64(q.Z)
				tag := sc.shellTag(0, vi)
				sf := f.surfaceField(tag)
				brickSide := sculptBrick * sf.voxel
				key := [4]int64{
					int64(math.Floor((sx - sf.minB[0]) / brickSide)),
					int64(math.Floor((sy - sf.minB[1]) / brickSide)),
					int64(math.Floor((sz - sf.minB[2]) / brickSide)),
					int64(tag),
				}
				if keep == nil || key != lastKey {
					keep, lastKey = keepAt(key), key
				}
				sf.blendOf(keep, sx, sy, sz, 0, w, nil, blendColour)
				if !uniform {
					c := f.blendColorAt(w, sx, sy, sz)
					vc[vi] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
				}
				if len(used) > 1 {
					clear(matW)
					for _, pi := range keep.prims {
						matW[f.prims[pi].mat] += w[pi]
					}
					best := used[0]
					for _, m := range used[1:] {
						if matW[m] > matW[best] {
							best = m
						}
					}
					vertMat[vi] = best
				}
			}
		}); err != nil {
			return out, err
		}
		if !uniform {
			p.VertexColors = vc
			p.Material.BaseColor = withAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			out.VertexColors = true
		}
		if len(used) == 1 {
			return finish(used, []int{tris})
		}
		triMat = make([]int, tris)
		idx := p.Mesh.Indices
		for t := range tris {
			m0, m1, m2 := vertMat[idx[3*t]], vertMat[idx[3*t+1]], vertMat[idx[3*t+2]]
			switch {
			case m0 == m1 || m0 == m2:
				triMat[t] = m0
			case m1 == m2:
				triMat[t] = m1
			default:
				triMat[t] = min(m0, min(m1, m2))
			}
		}
	} else {
		// Each vertex blends on the field of the surface it came from: the main solid, or its separate shell.
		blendAt := func(vi uint32, v math3d.Vec3, w []float64) math3d.Vec3 {
			q := inv.TransformPoint(v)
			f.surfaceField(sc.shellTag(0, int(vi))).Blend(float64(q.X), float64(q.Y), float64(q.Z), 0, w, nil, false)
			return q
		}
		if !uniform {
			vc := make([]math3d.Vec4, len(p.Mesh.Positions))
			if err := parallelChunksCtx(ctx, len(vc), func(lo, hi int) {
				w := make([]float64, len(f.prims))
				for vi := lo; vi < hi; vi++ {
					if (vi&63) == 0 && ctx.Err() != nil {
						return
					}
					q := blendAt(uint32(vi), p.Mesh.Positions[vi], w)
					c := f.blendColorAt(w, float64(q.X), float64(q.Y), float64(q.Z))
					vc[vi] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
				}
			}); err != nil {
				return out, err
			}
			p.VertexColors = vc
			p.Material.BaseColor = withAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			out.VertexColors = true
		}
		if len(used) == 1 {
			return finish(used, []int{tris})
		}

		// Assign each triangle the material with the most summed primitive weight at its centroid; the strict comparison in list order sends ties to the earlier material.
		triMat = make([]int, tris)
		idx := p.Mesh.Indices
		pos := p.Mesh.Positions
		if err := parallelChunksCtx(ctx, tris, func(lo, hi int) {
			w := make([]float64, len(f.prims))
			matW := make([]float64, len(f.materials))
			for t := lo; t < hi; t++ {
				if (t&63) == 0 && ctx.Err() != nil {
					return
				}
				c := pos[idx[3*t]].Add(pos[idx[3*t+1]]).Add(pos[idx[3*t+2]]).Scale(1.0 / 3)
				blendAt(idx[3*t], c, w)
				clear(matW)
				for i, wi := range w {
					matW[f.prims[i].mat] += wi
				}
				best := used[0]
				for _, m := range used[1:] {
					if matW[m] > matW[best] {
						best = m
					}
				}
				triMat[t] = best
			}
		}); err != nil {
			return out, err
		}
	}
	counts := make([]int, len(f.materials))
	for _, m := range triMat {
		counts[m]++
	}
	if !split {
		var mats, partCounts []int
		for _, m := range used {
			if counts[m] > 0 {
				mats = append(mats, m)
				partCounts = append(partCounts, counts[m])
			}
		}
		// The whole part keeps BaseMaterial and there is no per-material glTF primitive to name.
		res, err := finish(mats, partCounts)
		res.GLBMaterialNames = nil
		return res, err
	}
	var parts []scenemodel.Part
	var mats, partCounts []int
	var tags [][]int32
	for _, m := range used {
		if counts[m] == 0 {
			continue
		}
		np := *p
		np.Material = f.materials[m].mat
		np.Material.BaseColor = withAlpha(p.Material.BaseColor, f.materials[m].mat.BaseColor)
		np.Mesh, np.VertexColors = subMesh(p.Mesh, p.VertexColors, triMat, m)
		if sc.sculptShellTags != nil {
			tags = append(tags, subTags(sc.sculptShellTags[0], p.Mesh.Indices, triMat, m))
		}
		parts = append(parts, np)
		mats = append(mats, m)
		partCounts = append(partCounts, counts[m])
	}
	if len(parts) > 1 {
		setSculptParts(b, d, parts)
		if sc.sculptShellTags != nil {
			sc.sculptShellTags = tags
		}
	} else {
		// Every triangle went to one material, so the part stays whole and only takes that material.
		bc := p.Material.BaseColor
		p.Material = f.materials[mats[0]].mat
		p.Material.BaseColor = withAlpha(bc, p.Material.BaseColor)
	}
	return finish(mats, partCounts)
}

// subMesh copies the triangles of m whose triMat entry is mat into a new mesh, with the vertices they reference (and their normals, UVs, second UVs, tangents, mesh colours and the vertex colours vc) renumbered in first-use order.
func subMesh(m render3d.Mesh, vc []math3d.Vec4, triMat []int, mat int) (render3d.Mesh, []math3d.Vec4) {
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
func subTags(tags []int32, indices []uint32, triMat []int, mat int) []int32 {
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
