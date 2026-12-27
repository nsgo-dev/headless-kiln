package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ParseMeshSubmeshSort validates and canonicalizes a sort mode of OneMesh.
func ParseMeshSubmeshSort(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return "none", nil
	case "draw-order":
		return "draw-order", nil
	case "tris-desc":
		return "tris-desc", nil
	case "material":
		return "material", nil
	default:
		return "", fmt.Errorf("unknown sort mode %q (want none, draw-order, tris-desc, or material)", s)
	}
}

type msbmGLTFMatInfo struct {
	modelKey string
	matIdx   int
	name     string
}

type msbmSubmeshItem struct {
	index     int
	material  string
	alphaRank int
	triangles int
	bounds    math3d.AABB
	part      scenemodel.Part
}

func msbmAlphaRank(m render3d.AlphaMode) int {
	switch m {
	case render3d.AlphaMask:
		return 1
	case render3d.AlphaBlend:
		return 2
	default:
		return 0
	}
}

func msbmResolveGLTFMaterials(b *scenemodel.Built) map[*scenemodel.Part]msbmGLTFMatInfo {
	out := make(map[*scenemodel.Part]msbmGLTFMatInfo)
	if b == nil || len(b.Models) == 0 {
		return out
	}
	byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			byNode[d.Node] = d
		}
	}
	modelKeys := make([]string, 0, len(b.Models))
	for k := range b.Models {
		modelKeys = append(modelKeys, k)
	}
	sort.Strings(modelKeys)

	for _, mk := range modelKeys {
		m := b.Models[mk]
		if m == nil || m.Doc == nil {
			continue
		}
		for ni, n := range m.Nodes {
			if n == nil || ni >= len(m.Doc.Nodes) {
				continue
			}
			d := byNode[n]
			if d == nil {
				continue
			}
			meshIdx := m.Doc.Nodes[ni].Mesh
			if meshIdx < 0 || meshIdx >= len(m.Doc.Meshes) {
				continue
			}
			var mats []int
			for _, prim := range m.Doc.Meshes[meshIdx].Primitives {
				if prim.Mode == gltf.ModeTriangles || prim.Mode == gltf.ModeTriangleStrip || prim.Mode == gltf.ModeTriangleFan {
					mats = append(mats, prim.Material)
				}
			}
			if len(mats) != len(d.Parts) {
				continue
			}
			for pi, mi := range mats {
				if mi < 0 || mi >= len(m.Doc.Materials) {
					continue
				}
				out[&d.Parts[pi]] = msbmGLTFMatInfo{
					modelKey: mk,
					matIdx:   mi,
					name:     strings.TrimSpace(m.Doc.Materials[mi].Name),
				}
			}
		}
	}
	return out
}

func msbmMaterialName(p *scenemodel.Part, gi msbmGLTFMatInfo) string {
	if n := strings.TrimSpace(p.Material.Name); n != "" {
		return n
	}
	if gi.name != "" {
		return gi.name
	}
	if gi.modelKey != "" {
		return fmt.Sprintf("material_%d", gi.matIdx)
	}
	return fmt.Sprintf("material_%d", p.MaterialID)
}

func msbmNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msbmExtractSubmeshes(b *scenemodel.Built, keep func(*scenemodel.Part) bool) []*msbmSubmeshItem {
	partGLTF := msbmResolveGLTFMaterials(b)
	var items []*msbmSubmeshItem
	idx := 0

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !msbmNodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 || !keep(p) {
				continue
			}
			wPos, wNorm, wTan, flipWinding := msbmTransformPart(d.Node, p)
			indices, triCount := msbmBuildIndices(p.Mesh.Indices, nPos, flipWinding)
			if triCount == 0 {
				continue
			}

			aabb := math3d.AABBEmpty()
			for _, pos := range wPos {
				if msbmIsFiniteVec3(pos) {
					aabb = aabb.ExpandPoint(pos)
				}
			}

			matName := msbmMaterialName(p, partGLTF[p])
			mat := p.Material
			mat.Name = matName

			meshCopy := render3d.Mesh{
				Positions:    wPos,
				Normals:      wNorm,
				Tangents:     wTan,
				Indices:      indices,
				UVs:          msbmCloneVec2s(p.Mesh.UVs),
				UV2s:         msbmCloneVec2s(p.Mesh.UV2s),
				Colors:       msbmCloneColors(p.Mesh.Colors),
				LinearColors: msbmCloneVec4s(p.Mesh.LinearColors),
			}
			vColors := msbmCloneVec4s(p.VertexColors)
			if len(vColors) == nPos && len(meshCopy.LinearColors) == nPos {
				meshCopy.LinearColors = vColors
			}

			partCopy := scenemodel.Part{
				MeshID:       p.MeshID,
				MaterialID:   p.MaterialID,
				Mesh:         meshCopy,
				Material:     mat,
				VertexColors: vColors,
			}

			items = append(items, &msbmSubmeshItem{
				index:     idx,
				material:  matName,
				alphaRank: msbmAlphaRank(mat.AlphaMode),
				triangles: triCount,
				bounds:    aabb,
				part:      partCopy,
			})
			idx++
		}
	}
	return items
}

func msbmSortItems(items []*msbmSubmeshItem, sortMode string) {
	switch sortMode {
	case "draw-order":
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.alphaRank != b.alphaRank {
				return a.alphaRank < b.alphaRank
			}
			if a.triangles != b.triangles {
				return a.triangles > b.triangles
			}
			return a.index < b.index
		})
	case "tris-desc":
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.triangles != b.triangles {
				return a.triangles > b.triangles
			}
			return a.index < b.index
		})
	case "material":
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.material != b.material {
				return a.material < b.material
			}
			return a.index < b.index
		})
	}
}

func msbmBuildScene(name string, kept []*msbmSubmeshItem) *scenemodel.Built {
	if name == "" {
		name = "mesh"
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)

	parts := make([]scenemodel.Part, 0, len(kept))
	aabb := math3d.AABBEmpty()
	var nextID uint32 = 1
	for _, it := range kept {
		p := it.part
		p.MeshID = nextID
		p.MaterialID = nextID
		nextID++
		parts = append(parts, p)
		if !it.bounds.Empty() {
			aabb = aabb.Union(it.bounds)
		}
	}
	if !aabb.Empty() {
		node.SetLocalBounds(aabb)
	}

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

// OneMesh copies the visible parts of b that keep accepts into one static mesh, a primitive per part with the transforms above it baked in, named name. sortMode orders the primitives: none keeps their order, draw-order puts opaque before masked before blended ones, each by triangle count from most to least for the GPU's early depth test, tris-desc sorts by triangle count alone and material by material name. b is left as it is.
func OneMesh(b *scenemodel.Built, name, sortMode string, keep func(*scenemodel.Part) bool) (*scenemodel.Built, error) {
	if b == nil {
		return nil, errors.New("nil built scene")
	}
	sortMode, err := ParseMeshSubmeshSort(sortMode)
	if err != nil {
		return nil, err
	}
	items := msbmExtractSubmeshes(b, keep)
	if len(items) == 0 {
		return nil, errors.New("no part with triangles is left")
	}
	msbmSortItems(items, sortMode)
	return msbmBuildScene(name, items), nil
}

func msbmTransformPart(node *scene3d.Node, p *scenemodel.Part) (positions []math3d.Vec3, normals []math3d.Vec3, tangents []math3d.Vec4, flipWinding bool) {
	nPos := len(p.Mesh.Positions)
	wm := math3d.Mat4Identity()
	if node != nil {
		wm = node.WorldMatrix()
	}
	if wm == math3d.Mat4Identity() {
		return msbmCloneVec3s(p.Mesh.Positions), msbmCloneVec3s(p.Mesh.Normals), msbmCloneVec4s(p.Mesh.Tangents), false
	}

	flipWinding = msbmMat3Det(wm) < 0
	nm := msbmNormalMatrix3(wm)

	positions = make([]math3d.Vec3, nPos)
	for i, pos := range p.Mesh.Positions {
		positions[i] = wm.TransformPoint(pos)
	}

	if len(p.Mesh.Normals) == nPos {
		normals = make([]math3d.Vec3, nPos)
		for i, n := range p.Mesh.Normals {
			tn := msbmMulMat3Vec3(nm, n)
			if tn.LenSq() > 1e-12 {
				normals[i] = tn.Norm()
			} else {
				normals[i] = math3d.Vec3{Y: 1}
			}
		}
	}

	if len(p.Mesh.Tangents) == nPos {
		tangents = make([]math3d.Vec4, nPos)
		for i, t := range p.Mesh.Tangents {
			tv := msbmMulMat4Upper3(wm, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			if tv.LenSq() > 1e-12 {
				tv = tv.Norm()
			} else {
				tv = math3d.Vec3{X: 1}
			}
			w := t.W
			if flipWinding {
				w = -w
			}
			tangents[i] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: w}
		}
	}
	return positions, normals, tangents, flipWinding
}

func msbmBuildIndices(src []uint32, nPos int, flipWinding bool) ([]uint32, int) {
	if len(src) > 0 {
		out := make([]uint32, 0, len(src))
		tris := 0
		for i := 0; i+2 < len(src); i += 3 {
			i0, i1, i2 := src[i], src[i+1], src[i+2]
			if int(i0) >= nPos || int(i1) >= nPos || int(i2) >= nPos {
				continue
			}
			if flipWinding {
				i1, i2 = i2, i1
			}
			out = append(out, i0, i1, i2)
			tris++
		}
		return out, tris
	}
	tris := nPos / 3
	if tris == 0 {
		return nil, 0
	}
	out := make([]uint32, 0, tris*3)
	for i := 0; i < tris; i++ {
		i0, i1, i2 := uint32(i*3), uint32(i*3+1), uint32(i*3+2)
		if flipWinding {
			i1, i2 = i2, i1
		}
		out = append(out, i0, i1, i2)
	}
	return out, tris
}

func msbmCloneVec2s(s []math3d.Vec2) []math3d.Vec2 {
	if len(s) == 0 {
		return nil
	}
	out := make([]math3d.Vec2, len(s))
	copy(out, s)
	return out
}

func msbmCloneVec3s(s []math3d.Vec3) []math3d.Vec3 {
	if len(s) == 0 {
		return nil
	}
	out := make([]math3d.Vec3, len(s))
	copy(out, s)
	return out
}

func msbmCloneVec4s(s []math3d.Vec4) []math3d.Vec4 {
	if len(s) == 0 {
		return nil
	}
	out := make([]math3d.Vec4, len(s))
	copy(out, s)
	return out
}

func msbmCloneColors[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	out := make([]T, len(s))
	copy(out, s)
	return out
}

func msbmIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func msbmMat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func msbmNormalMatrix3(m math3d.Mat4) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	c00 := e*i - f*h
	c01 := -(d*i - f*g)
	c02 := d*h - e*g
	c10 := -(b*i - c*h)
	c11 := a*i - c*g
	c12 := -(a*h - b*g)
	c20 := b*f - c*e
	c21 := -(a*f - c*d)
	c22 := a*e - b*d
	det := a*c00 + b*c01 + c*c02
	if math.Abs(float64(det)) < 1e-12 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	return [9]float32{
		c00 * inv, c01 * inv, c02 * inv,
		c10 * inv, c11 * inv, c12 * inv,
		c20 * inv, c21 * inv, c22 * inv,
	}
}

func msbmMulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

func msbmMulMat4Upper3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}
