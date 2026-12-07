package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
	// GLBMaterialNames names each part's glTF material "<object>_<material>", or is nil when the sculpt declares no materials and the exporter's own names stand, or when the part was not split.
	GLBMaterialNames []string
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
		mat.BaseColor = c
	} else {
		mat.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	return mat
}

// PaintSculpt colours and splits the single part of sc, a sculpt wrapped by WrapSculptAsScene whose mesh modifiers have already run, and toWorld the transform those modifiers applied from sculpt space (MeshProcessReport.Transform). It runs after the modifiers because smoothing, decimation and unwrapping move and re-create vertices. When the primitives' colours differ, every vertex gets the colours blended by SculptField.Blend at its sculpt-space position and the material's base colour becomes white. When the primitives use more than one material, each triangle goes to the material with the most blend weight at its centroid (ties to the earlier material), and with split the part is split into one part per used material, in material list order. Without split (for formats such as .obj and .stl that carry no materials, where splitting would write every seam vertex once per part and leave the file open along the seams) the part stays one mesh with the first used material, and Materials still reports each material's triangle count. A sculpt with one colour and one material is left as it is.
func PaintSculpt(sc *Scene, f *SculptField, toWorld math3d.Mat4, split bool) (SculptPaint, error) {
	var out SculptPaint
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 1 {
		return out, errors.New("sculpt paint: expected one drawable with one part")
	}
	b := sc.Built
	d := b.Drawables[0]
	p := &d.Parts[0]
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

	inv, ok := toWorld.Inverse()
	if !ok {
		return out, errors.New("sculpt paint: the mesh transform is not invertible")
	}
	blendAt := func(v math3d.Vec3, w []float64) {
		q := inv.TransformPoint(v)
		f.Blend(float64(q.X), float64(q.Y), float64(q.Z), 0, w, nil, false)
	}
	if !uniform {
		vc := make([]math3d.Vec4, len(p.Mesh.Positions))
		parallelChunks(len(vc), func(lo, hi int) {
			w := make([]float64, len(f.prims))
			for vi := lo; vi < hi; vi++ {
				blendAt(p.Mesh.Positions[vi], w)
				var r, g, bl float64
				for i, wi := range w {
					if wi == 0 {
						continue
					}
					c := f.prims[i].color
					r += wi * float64(c.X)
					g += wi * float64(c.Y)
					bl += wi * float64(c.Z)
				}
				vc[vi] = math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(bl), W: 1}
			}
		})
		p.VertexColors = vc
		p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		out.VertexColors = true
	}
	if len(used) == 1 {
		return finish(used, []int{tris})
	}

	// Assign each triangle the material with the most summed primitive weight at its centroid; the strict comparison in list order sends ties to the earlier material.
	triMat := make([]int, tris)
	idx := p.Mesh.Indices
	pos := p.Mesh.Positions
	parallelChunks(tris, func(lo, hi int) {
		w := make([]float64, len(f.prims))
		matW := make([]float64, len(f.materials))
		for t := lo; t < hi; t++ {
			c := pos[idx[3*t]].Add(pos[idx[3*t+1]]).Add(pos[idx[3*t+2]]).Scale(1.0 / 3)
			blendAt(c, w)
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
	})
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
	for _, m := range used {
		if counts[m] == 0 {
			continue
		}
		np := *p
		np.Material = f.materials[m].mat
		np.Material.BaseColor = p.Material.BaseColor
		np.Mesh, np.VertexColors = subMesh(p.Mesh, p.VertexColors, triMat, m)
		parts = append(parts, np)
		mats = append(mats, m)
		partCounts = append(partCounts, counts[m])
	}
	if len(parts) > 1 {
		setSculptParts(b, d, parts)
	} else {
		// Every triangle went to one material, so the part stays whole and only takes that material.
		bc := p.Material.BaseColor
		p.Material = f.materials[mats[0]].mat
		p.Material.BaseColor = bc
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

// RenameGLBMaterials sets the name of the material each mesh primitive of glb uses, in the order the primitives appear across the meshes, to names (one per primitive), and repacks the binary glTF. This works around a gap in NSGo Game: ExportGLB (materialExportName in pkg/scenemodel/export_glb.go) names materials it did not load from a file "material_<id>", and scenemodel.Part carries no material name to give it instead.
func RenameGLBMaterials(glb []byte, names []string) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("rename glb materials: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("rename glb materials: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) {
			return nil, errors.New("rename glb materials: truncated BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("rename glb materials: %w", err)
	}
	var meshes []struct {
		Primitives []struct {
			Material *int `json:"material"`
		} `json:"primitives"`
	}
	var materials []map[string]json.RawMessage
	if err := json.Unmarshal(doc["meshes"], &meshes); err != nil {
		return nil, fmt.Errorf("rename glb materials: meshes: %w", err)
	}
	if err := json.Unmarshal(doc["materials"], &materials); err != nil {
		return nil, fmt.Errorf("rename glb materials: materials: %w", err)
	}
	k := 0
	for _, m := range meshes {
		for _, pr := range m.Primitives {
			if k >= len(names) || pr.Material == nil || *pr.Material < 0 || *pr.Material >= len(materials) {
				return nil, fmt.Errorf("rename glb materials: primitive %d has no material to name", k)
			}
			nb, err := json.Marshal(names[k])
			if err != nil {
				return nil, err
			}
			materials[*pr.Material]["name"] = nb
			k++
		}
	}
	if k != len(names) {
		return nil, fmt.Errorf("rename glb materials: %d names for %d primitives", len(names), k)
	}
	mb, err := json.Marshal(materials)
	if err != nil {
		return nil, err
	}
	doc["materials"] = mb
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}
