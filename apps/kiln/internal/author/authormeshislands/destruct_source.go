package authormeshislands

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// destructChartEps is how far the UVs and colours of two triangles may differ, carried on across the whole prop, for both to count as one chart.
const destructChartEps = 1e-4

// destructSource is what the surface of the prop file looks like, for the outer faces of the intact mesh and of the chunks to keep.
type destructSource struct {
	// materials are the prop's own, in the order it draws them; it is empty for a file that names none, such as an .stl.
	materials []destructMaterial
	// charts are the flat pieces of the prop's texture mapping and vertex colours by the material name of the solids' faces that lie on them. It is nil for a prop of one material that reads no texture and no vertex colour, whose outer faces need the material alone.
	charts map[string]*destructChart
	origin cadcore.Vec3
}

type destructMaterial struct {
	name string
	mat  scenemodel.Material
	// uvSets is how many UV sets the parts that draw the material have, and colors says whether they have vertex colours.
	uvSets int
	colors bool
}

// destructChart holds the UVs and colours of a triangle as linear functions of the position, so they reach over whatever the fracture cuts from it.
type destructChart struct {
	material int
	normal   cadcore.Vec3
	// uvs has two functions for each UV set of the triangle's part, and color four, or none without vertex colours.
	uvs, color []destructLinear
}

// destructLinear is the function g·(p-origin) + c.
type destructLinear struct {
	g cadcore.Vec3
	c float64
}

func (l destructLinear) at(p cadcore.Vec3) float32 { return float32(l.g.Dot(p) + l.c) }

// newDestructSource reads the look of m and names the chart of each of its triangles, or returns nil names when the outer faces need no charts.
func newDestructSource(m *sceneclothedit3.MeshSurface) (*destructSource, []string) {
	named := map[*scenemodel.Part]bool{}
	scenelod.WalkGLTFPartMaterials(m.Scene.Built, func(string) {}, func(_ string, p *scenemodel.Part, _ int, _ *gltf.Material) { named[p] = true })
	bounds := cadcore.EmptyBBox()
	for _, v := range m.Verts {
		bounds.Expand(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	s := &destructSource{origin: bounds.Center()}
	index := map[uint32]int{}
	used := map[string]bool{DestructInnerMaterialName: true}
	plain, declared := true, false
	for i, p := range m.Parts {
		if i > 0 && p == m.Parts[i-1] {
			continue
		}
		k, ok := index[p.MaterialID]
		if !ok {
			k = len(s.materials)
			index[p.MaterialID] = k
			base := strings.TrimSpace(p.MaterialExportName())
			name := base
			for n := 1; used[name]; n++ {
				name = fmt.Sprintf("%s.%03d", base, n)
			}
			used[name] = true
			s.materials = append(s.materials, destructMaterial{name: name, mat: p.Material})
			plain = plain && k == 0 && len(sceneuvsets.Textures(&p.Material)) == 0
		}
		mat := &s.materials[k]
		mat.uvSets = max(mat.uvSets, len(destructUVSets(&p.Mesh)))
		if len(p.VertexColors) > 0 && len(p.VertexColors) == len(p.Mesh.Positions) {
			mat.colors, plain = true, false
		}
		declared = declared || named[p] || p.SourceMaterialName() != ""
	}
	if plain {
		if !declared {
			s.materials = nil
		}
		return s, nil
	}

	s.charts = map[string]*destructChart{}
	diag := max(bounds.Size().Len(), 1e-9)
	names := make([]string, len(m.Tris))
	byLook := map[string]string{}
	for i, t := range m.Tris {
		c, look := s.chart(m, i, t, index[m.Parts[i].MaterialID], diag)
		name, ok := byLook[look]
		if !ok {
			name = fmt.Sprintf("%s_%d", DestructOuterMaterialName, len(s.charts))
			byLook[look] = name
			s.charts[name] = c
		}
		names[i] = name
	}
	return s, names
}

// chart returns the chart of triangle i of m and a key that is the same for the triangles it reaches over: those of the same material that face the same way and whose UVs and colours carry its own on.
func (s *destructSource) chart(m *sceneclothedit3.MeshSurface, i int, t [3]int32, material int, diag float64) (*destructChart, string) {
	var p [3]cadcore.Vec3
	for k, v := range t {
		p[k] = cadcore.Vec3{X: m.Verts[v][0], Y: m.Verts[v][1], Z: m.Verts[v][2]}.Sub(s.origin)
	}
	c := &destructChart{material: material}
	e1, e2 := p[1].Sub(p[0]), p[2].Sub(p[0])
	n := e1.Cross(e2)
	area2 := n.LenSq()
	if area2 <= 1e-24*diag*diag*diag*diag {
		return c, fmt.Sprint(material)
	}
	c.normal = n.Norm()
	// e1 and e2 are 1 along their own of these directions and 0 along the other.
	d1, d2 := e2.Cross(n).Scale(1/area2), n.Cross(e1).Scale(1/area2)
	key := []int64{int64(material), int64(math.Round(c.normal.X * 1e3)), int64(math.Round(c.normal.Y * 1e3)), int64(math.Round(c.normal.Z * 1e3))}
	linear := func(a [3]float32) destructLinear {
		g := d1.Scale(float64(a[1]) - float64(a[0])).Add(d2.Scale(float64(a[2]) - float64(a[0])))
		l := destructLinear{g: g, c: float64(a[0]) - g.Dot(p[0])}
		for _, v := range [4]float64{g.X * diag, g.Y * diag, g.Z * diag, l.c} {
			key = append(key, int64(math.Round(v/destructChartEps)))
		}
		return l
	}
	part, at := m.Parts[i], m.Corners[i]
	for _, set := range destructUVSets(&part.Mesh) {
		a, b, d := set[at[0]], set[at[1]], set[at[2]]
		c.uvs = append(c.uvs, linear([3]float32{a.X, b.X, d.X}), linear([3]float32{a.Y, b.Y, d.Y}))
	}
	key = append(key, int64(len(c.uvs)))
	if len(part.VertexColors) == len(part.Mesh.Positions) {
		a, b, d := part.VertexColors[at[0]], part.VertexColors[at[1]], part.VertexColors[at[2]]
		c.color = []destructLinear{linear([3]float32{a.X, b.X, d.X}), linear([3]float32{a.Y, b.Y, d.Y}), linear([3]float32{a.Z, b.Z, d.Z}), linear([3]float32{a.W, b.W, d.W})}
	}
	return c, fmt.Sprint(key)
}

// destructUVSets returns the UV sets of m, TEXCOORD_0 first, up to the first one it lacks.
func destructUVSets(m *render3d.Mesh) [][]math3d.Vec2 {
	var out [][]math3d.Vec2
	for _, set := range append([][]math3d.Vec2{m.UVs, m.UV2s}, m.ExtraUVs...) {
		if len(set) != len(m.Positions) || len(set) == 0 {
			break
		}
		out = append(out, set)
	}
	return out
}

// paint gives mesh, faces of the solids that lie on c moved by -offset, the UVs of c and returns their colours, nil for a material without any. A face turned from c, which closes a hole of the prop beside it, and a triangle without UVs keep the planar first UV set mesh has.
func (s *destructSource) paint(mesh *render3d.Mesh, c *destructChart, offset cadcore.Vec3) []math3d.Vec4 {
	mat := &s.materials[c.material]
	extra := make([][]math3d.Vec2, max(mat.uvSets-1, 0))
	for k := range extra {
		extra[k] = make([]math3d.Vec2, len(mesh.Positions))
	}
	var colors []math3d.Vec4
	for i, v := range mesh.Positions {
		p := cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}.Add(offset).Sub(s.origin)
		n := mesh.Normals[i]
		if len(c.uvs) > 0 && math.Abs(c.normal.Dot(cadcore.Vec3{X: float64(n.X), Y: float64(n.Y), Z: float64(n.Z)})) > 0.9 {
			mesh.UVs[i] = math3d.Vec2{X: c.uvs[0].at(p), Y: c.uvs[1].at(p)}
		}
		for k := range extra {
			extra[k][i] = mesh.UVs[i]
			if j := 2 * (k + 1); j < len(c.uvs) {
				extra[k][i] = math3d.Vec2{X: c.uvs[j].at(p), Y: c.uvs[j+1].at(p)}
			}
		}
		if mat.colors {
			color := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			if c.color != nil {
				unit := func(l destructLinear) float32 { return min(max(l.at(p), 0), 1) }
				color = math3d.Vec4{X: unit(c.color[0]), Y: unit(c.color[1]), Z: unit(c.color[2]), W: unit(c.color[3])}
			}
			colors = append(colors, color)
		}
	}
	if len(extra) > 0 {
		mesh.UV2s, mesh.ExtraUVs = extra[0], extra[1:]
	}
	return colors
}

// parts triangulates m, the intact prop or a chunk whose center of mass is at offset, into a part per material: the outer ones have the MaterialIDs from 1 up and the inner one the ID after them. It counts the parts in meshID and notes the names of the materials they use in matNames.
func (l *destructLooks) parts(m *cadcore.PolyMesh, offset, uvOrigin cadcore.Vec3, uvScale float64, meshID *uint32, matNames map[uint32]string) []scenemodel.Part {
	outer := []destructMaterial{{name: DestructOuterMaterialName, mat: l.outerMat}}
	var charts map[string]*destructChart
	if l.source != nil && l.source.charts != nil {
		charts = l.source.charts
		if len(l.source.materials) > 1 {
			outer = l.source.materials
		}
	}
	var out []scenemodel.Part
	at := map[uint32]int{}
	for _, tp := range TriangulateWithPlanarUVs(m, offset, uvOrigin, uvScale, DestructOuterMaterialName) {
		id, mat, name := uint32(1), outer[0].mat, outer[0].name
		var colors []math3d.Vec4
		if tp.Material == DestructInnerMaterialName {
			id, mat, name = uint32(len(outer)+1), l.innerMat, DestructInnerMaterialName
		} else if c := charts[tp.Material]; c != nil {
			colors = l.source.paint(&tp.Mesh, c, offset)
			id, mat, name = uint32(c.material+1), outer[c.material].mat, outer[c.material].name
			if i, ok := at[id]; ok {
				appendDestructMesh(&out[i], tp.Mesh, colors)
				continue
			}
			at[id] = len(out)
		}
		*meshID++
		matNames[id] = name
		out = append(out, scenemodel.Part{Mesh: tp.Mesh, VertexColors: colors, MeshID: *meshID, Material: mat, MaterialID: id})
	}
	return out
}

// appendDestructMesh adds the triangles of m, which has the attributes p has, to p.
func appendDestructMesh(p *scenemodel.Part, m render3d.Mesh, colors []math3d.Vec4) {
	base := uint32(len(p.Mesh.Positions))
	p.Mesh.Positions = append(p.Mesh.Positions, m.Positions...)
	p.Mesh.Normals = append(p.Mesh.Normals, m.Normals...)
	p.Mesh.UVs = append(p.Mesh.UVs, m.UVs...)
	p.Mesh.UV2s = append(p.Mesh.UV2s, m.UV2s...)
	for k := range p.Mesh.ExtraUVs {
		p.Mesh.ExtraUVs[k] = append(p.Mesh.ExtraUVs[k], m.ExtraUVs[k]...)
	}
	p.VertexColors = append(p.VertexColors, colors...)
	for _, i := range m.Indices {
		p.Mesh.Indices = append(p.Mesh.Indices, base+i)
	}
}
