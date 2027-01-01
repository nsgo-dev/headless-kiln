package meshnodes

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// attribute returns the attribute of m called name, nil for none.
func attribute(m *blend.Mesh, name string) *blend.Attribute {
	for i := range m.Attributes {
		if m.Attributes[i].Name == name {
			return &m.Attributes[i]
		}
	}
	return nil
}

// atCorner returns the values attribute a gives corner c of face f.
func atCorner(m *blend.Mesh, a *blend.Attribute, f, c int) []float32 {
	i := c
	switch a.Domain {
	case "point":
		i = int(m.CornerVerts[c])
	case "face":
		i = f
	case "edge":
		return nil
	}
	if (i+1)*a.Components > len(a.Values) {
		return nil
	}
	return a.Values[i*a.Components : (i+1)*a.Components]
}

// facesOf returns the faces of m that belong to each source, counted from 1, those of index 0 being new: faces without a source join the one they share a vertex with.
func facesOf(m *blend.Mesh, sources int) [][]int32 {
	of := make([]int, m.Faces())
	at := make([][]int32, len(m.Positions))
	a := attribute(m, sourceAttr)
	var queue []int32
	for f := range of {
		first, last := m.Face(f)
		for c := first; c < last; c++ {
			at[m.CornerVerts[c]] = append(at[m.CornerVerts[c]], int32(f))
		}
		if a == nil || first == last {
			continue
		}
		if v := atCorner(m, a, f, first); v != nil {
			if s := int(v[0]); s > 0 && s <= sources {
				of[f] = s
				queue = append(queue, int32(f))
			}
		}
	}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		first, last := m.Face(int(f))
		for c := first; c < last; c++ {
			for _, g := range at[m.CornerVerts[c]] {
				if of[g] == 0 {
					of[g] = of[f]
					queue = append(queue, g)
				}
			}
		}
	}
	out := make([][]int32, sources+1)
	for f, s := range of {
		out[s] = append(out[s], int32(f))
	}
	return out
}

// shape is a mesh a graph made with what its parts need of it: its corner normals, and the same mesh with each morph target full on.
type shape struct {
	mesh    *blend.Mesh
	normals [][3]float32
	// moved and turned are the positions and corner normals of each target; moved is nil when the graph gives a target another topology, whose vertices then move as the attributes that went through the graph say.
	moved  [][][3]float32
	turned [][][3]float32
}

func newShape(m *blend.Mesh) *shape {
	return &shape{mesh: m, normals: m.CornerNormals(blenderVersion)}
}

// addTarget adds morph target t, which made the mesh m, and reports whether it has the shape's topology.
func (s *shape) addTarget(t int, m *blend.Mesh) bool {
	if slices.Equal(m.FaceOffsets, s.mesh.FaceOffsets) && slices.Equal(m.CornerVerts, s.mesh.CornerVerts) && len(m.Positions) == len(s.mesh.Positions) {
		s.moved = append(s.moved, m.Positions)
		s.turned = append(s.turned, m.CornerNormals(blenderVersion))
		return true
	}
	out := *s.mesh
	out.Positions = slices.Clone(s.mesh.Positions)
	if a := attribute(&out, fmt.Sprint(morphAttr, t)); a != nil && a.Domain == "point" && len(a.Values) == 3*len(out.Positions) {
		for v := range out.Positions {
			for k := range 3 {
				out.Positions[v][k] += a.Values[3*v+k]
			}
		}
	}
	s.moved = append(s.moved, out.Positions)
	s.turned = append(s.turned, out.CornerNormals(blenderVersion))
	return false
}

// newPart is a part of a source with its morph targets.
type newPart struct {
	part   scenemodel.Part
	morphs []scenemodel.MorphTarget
}

// parts makes the parts of source s from faces of the shape: one per material, in the order of the first face of each.
func (sh *shape) parts(s *source, faces []int32, lib *library) ([]newPart, error) {
	m := sh.mesh
	bySlot := map[int][]int32{}
	var order []int
	for _, f := range faces {
		slot := 0
		if m.MaterialIndex != nil {
			slot = max(0, min(int(m.MaterialIndex[f]), len(m.Materials)-1))
		}
		if bySlot[slot] == nil {
			order = append(order, slot)
		}
		bySlot[slot] = append(bySlot[slot], f)
	}
	slices.Sort(order)
	corners := len(m.CornerVerts)
	var uvs []blend.UVMap
	keep := 0
	for i, uv := range m.UVs {
		if len(uv.Data) != corners {
			break
		}
		uvs = append(uvs, uv)
		if i < s.uvs || !slices.ContainsFunc(s.mesh.UVs, func(g blend.UVMap) bool { return g.Name == uv.Name }) {
			keep = i + 1
		}
	}
	uvs = uvs[:keep]
	var colors []blend.ColorAttribute
	for i, c := range m.Colors {
		if i < s.colors || !slices.ContainsFunc(s.mesh.Colors, func(g blend.ColorAttribute) bool { return g.Name == c.Name }) {
			colors = append(colors, c)
		}
	}
	type custom struct {
		name string
		a    *blend.Attribute
	}
	var customs []custom
	for i := range m.Attributes {
		a := &m.Attributes[i]
		if !strings.HasPrefix(a.Name, "_") || s.lacks(strings.ToUpper(a.Name)) || a.Domain == "edge" || a.Components < 1 || a.Components > 4 || a.Type == "string" {
			continue
		}
		name := strings.ToUpper(a.Name)
		if slices.ContainsFunc(customs, func(c custom) bool { return c.name == name }) {
			continue
		}
		customs = append(customs, custom{name, a})
	}
	joints := map[int]int{}
	if s.skinned {
		for g, name := range m.VertexGroups {
			for ji, n := range s.d.Skin.Joints {
				if n != nil && n.Name == name {
					joints[g] = ji
					break
				}
			}
		}
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var out []newPart
	for _, slot := range order {
		var mt *blend.Material
		if slot < len(m.Materials) {
			mt = m.Materials[slot]
		}
		np := newPart{part: lib.part(mt)}
		p := &np.part
		// use is what one vertex of the part is made of.
		type use struct{ corner, face int }
		var uses []use
		index := map[string]uint32{}
		var key []byte
		num := func(xs ...float32) {
			for _, x := range xs {
				key = binary.LittleEndian.AppendUint32(key, math.Float32bits(x+0))
			}
		}
		normal := func(n [3]float32) {
			for _, x := range n {
				key = binary.LittleEndian.AppendUint16(key, uint16(int16(math.Round(float64(x)*20000))))
			}
		}
		for _, f := range bySlot[slot] {
			first, last := m.Face(int(f))
			if last-first < 3 {
				continue
			}
			p.Mesh.Faces = append(p.Mesh.Faces, uint32(last-first))
			for _, tri := range m.Triangles(int(f)) {
				for _, c := range tri {
					key = binary.LittleEndian.AppendUint32(key[:0], uint32(m.CornerVerts[c]))
					normal(sh.normals[c])
					for _, uv := range uvs {
						num(uv.Data[c][:]...)
					}
					for _, col := range colors {
						v := colorAt(m, &col, int(c))
						num(v[:]...)
					}
					for _, cu := range customs {
						num(atCorner(m, cu.a, int(f), int(c))...)
					}
					if s.morphNormals {
						for t := range s.morphs {
							normal(sh.turned[t][c])
						}
					}
					i, ok := index[string(key)]
					if !ok {
						i = uint32(len(uses))
						index[string(key)] = i
						uses = append(uses, use{int(c), int(f)})
					}
					p.Mesh.Indices = append(p.Mesh.Indices, i)
				}
			}
		}
		if len(p.Mesh.Indices) == 0 {
			continue
		}
		n := len(uses)
		if s.skinned {
			p.Skin = &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
			for i, u := range uses {
				v := m.CornerVerts[u.corner]
				var ws []blend.Weight
				if int(v) < len(m.Weights) {
					ws = m.Weights[v]
				}
				p.Skin.Joints[i], p.Skin.Weights[i] = influences(ws, joints)
				if p.Skin.Weights[i] == (math3d.Vec4{}) {
					p.Skin.Joints[i], p.Skin.Weights[i] = influences(s.nearest(m.Positions[v]), joints)
				}
				if p.Skin.Weights[i] == (math3d.Vec4{}) {
					p.Skin.Weights[i] = math3d.Vec4{X: 1}
				}
			}
		}
		p.Mesh.Positions = make([]math3d.Vec3, n)
		p.Mesh.Normals = make([]math3d.Vec3, n)
		for t, name := range s.morphs {
			np.morphs = append(np.morphs, scenemodel.MorphTarget{Name: name, Positions: make([]math3d.Vec3, n)})
			if s.morphNormals {
				np.morphs[t].Normals = make([]math3d.Vec3, n)
			}
		}
		mats := scenecore5.RestVertexMatrices(s.d, p, jms)
		mirrored := false
		for i, u := range uses {
			v := m.CornerVerts[u.corner]
			mat := mats(i)
			det := float64(mat.Mat3().Det())
			inv, ok := mat.Inverse()
			if !ok || math.Abs(det) < scenecore2.SkinSingularDet {
				return nil, fmt.Errorf("%s: its transform or a joint's flattens the mesh, so what the graph makes has no way back to it; apply the scale first", s.d.Node.Name)
			}
			mirrored = mirrored || det < 0
			local := func(n [3]float32) math3d.Vec3 { return mat.Mat3().Transpose().MulVec3(yUp(n)).Norm() }
			at := yUp(m.Positions[v])
			p.Mesh.Positions[i] = inv.TransformPoint(at)
			p.Mesh.Normals[i] = local(sh.normals[u.corner])
			for t := range np.morphs {
				np.morphs[t].Positions[i] = inv.TransformDir(yUp(sh.moved[t][v]).Sub(at))
				if s.morphNormals {
					np.morphs[t].Normals[i] = local(sh.turned[t][u.corner]).Sub(p.Mesh.Normals[i])
				}
			}
		}
		if mirrored {
			for t := 0; t < len(p.Mesh.Indices); t += 3 {
				p.Mesh.Indices[t+1], p.Mesh.Indices[t+2] = p.Mesh.Indices[t+2], p.Mesh.Indices[t+1]
			}
		}
		for k, uv := range uvs {
			set := make([]math3d.Vec2, n)
			for i, u := range uses {
				set[i] = math3d.Vec2{X: uv.Data[u.corner][0], Y: 1 - uv.Data[u.corner][1]}
			}
			switch k {
			case 0:
				p.Mesh.UVs = set
			case 1:
				p.Mesh.UV2s = set
			default:
				p.Mesh.ExtraUVs = append(p.Mesh.ExtraUVs, set)
			}
		}
		for k := range colors {
			set := make([]math3d.Vec4, n)
			for i, u := range uses {
				c := colorAt(m, &colors[k], u.corner)
				set[i] = math3d.Vec4{X: unit(c[0]), Y: unit(c[1]), Z: unit(c[2]), W: unit(c[3])}
			}
			if k == 0 {
				p.VertexColors = set
			} else {
				p.Mesh.ExtraColors = append(p.Mesh.ExtraColors, set)
			}
		}
		for _, cu := range customs {
			data := make([]float32, 0, n*cu.a.Components)
			for _, u := range uses {
				data = append(data, atCorner(m, cu.a, u.face, u.corner)...)
			}
			if len(data) != n*cu.a.Components {
				continue
			}
			if p.Mesh.Custom == nil {
				p.Mesh.Custom = map[string]render3d.VertexAttribute{}
			}
			p.Mesh.Custom[cu.name] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: cu.a.Components, Data: data}
		}
		out = append(out, np)
	}
	return out, nil
}

func unit(v float32) float32 { return max(0, min(1, v)) }

func colorAt(m *blend.Mesh, a *blend.ColorAttribute, c int) [4]float32 {
	if !a.Corner {
		c = int(m.CornerVerts[c])
	}
	if c >= len(a.Data) {
		return [4]float32{1, 1, 1, 1}
	}
	return a.Data[c]
}

// lacks reports whether custom attribute name is one of the model's that the source does not have.
func (s *source) lacks(name string) bool {
	return !slices.Contains(s.custom, name) && attribute(s.mesh, name) != nil
}

// nearest returns the weights of the source's vertex nearest to p.
func (s *source) nearest(p [3]float32) []blend.Weight {
	best, at := float32(math.MaxFloat32), int32(-1)
	for _, v := range s.verts {
		q := s.mesh.Positions[v]
		if d := (q[0]-p[0])*(q[0]-p[0]) + (q[1]-p[1])*(q[1]-p[1]) + (q[2]-p[2])*(q[2]-p[2]); d < best && len(s.mesh.Weights[v]) > 0 {
			best, at = d, v
		}
	}
	if at < 0 {
		return nil
	}
	return s.mesh.Weights[at]
}

// influences returns the four strongest of ws whose group is a joint, adding up to 1, or none.
func influences(ws []blend.Weight, joints map[int]int) (js [4]uint16, out math3d.Vec4) {
	kept := make([]blend.Weight, 0, len(ws))
	for _, w := range ws {
		if j, ok := joints[w.Group]; ok && w.Weight > 0 {
			kept = append(kept, blend.Weight{Group: j, Weight: w.Weight})
		}
	}
	slices.SortStableFunc(kept, func(a, b blend.Weight) int {
		switch {
		case a.Weight > b.Weight:
			return -1
		case a.Weight < b.Weight:
			return 1
		}
		return a.Group - b.Group
	})
	kept = kept[:min(4, len(kept))]
	var sum float32
	for _, w := range kept {
		sum += w.Weight
	}
	var v [4]float32
	for i, w := range kept {
		js[i], v[i] = uint16(w.Group), w.Weight/sum
	}
	return js, math3d.Vec4{X: v[0], Y: v[1], Z: v[2], W: v[3]}
}
