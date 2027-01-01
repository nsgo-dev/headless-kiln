package meshnodes

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshformula"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The attributes a joined mesh carries through a graph out of its sight: which mesh of the model a face is of, counted from 1, and how far each morph target moves a vertex.
const (
	sourceAttr = blend.SkinGroup + "kiln.source"
	morphAttr  = blend.SkinGroup + "kiln.morph."
)

// blenderVersion is the version whose rules shade the meshes graphs run on, that of the .blend files package geonodes writes.
const blenderVersion = 502

// customNormalCos is the cosine of the angle, about a degree, past which a mesh keeps normals of its own rather than those its faces give.
const customNormalCos = 0.9998

// zUp turns a vector of the model's frame to Blender's, Z up, and yUp turns it back.
func zUp(v math3d.Vec3) [3]float32 { return [3]float32{v.X, 0 - v.Z, v.Y} }
func yUp(v [3]float32) math3d.Vec3 { return math3d.Vec3{X: v[0], Y: v[2], Z: 0 - v[1]} }

// layerName is the name of UV map or colour attribute i, base for the first.
func layerName(base string, i int) string {
	if i == 0 {
		return base
	}
	return fmt.Sprintf("%s.%03d", base, i)
}

// UVLayer and ColorLayer are what a graph calls a model's first UV map and vertex colours.
const (
	UVLayer    = "UVMap"
	ColorLayer = "Color"
)

// library holds the materials of models by the names graphs know them by.
type library struct {
	parts map[string]scenemodel.Part
	names []string
	ids   map[libraryKey]string
	next  uint32
}

type libraryKey struct {
	built *scenemodel.Built
	id    uint32
}

func newLibrary() *library {
	return &library{parts: map[string]scenemodel.Part{}, ids: map[libraryKey]string{}, next: 1}
}

// name returns the name of the material of part p of b, taking it in.
func (l *library) name(b *scenemodel.Built, p *scenemodel.Part) string {
	k := libraryKey{b, p.MaterialID}
	if n, ok := l.ids[k]; ok {
		return n
	}
	base := p.Material.Name
	if base == "" {
		base = p.MaterialExportName()
	}
	if base == "" {
		base = "material"
	}
	name := base
	for i := 1; ; i++ {
		if _, taken := l.parts[name]; !taken {
			break
		}
		name = fmt.Sprintf("%s.%03d", base, i)
	}
	mat := p.Material
	mat.Name = name
	l.parts[name] = scenemodel.Part{Material: mat, MaterialID: p.MaterialID, Variants: p.Variants, NoReceiveShadow: p.NoReceiveShadow}
	l.names = append(l.names, name)
	l.ids[k] = name
	l.next = max(l.next, p.MaterialID+1)
	return name
}

// part returns a part without geometry of the material a graph calls mt.Name, one the graph itself makes included.
func (l *library) part(mt *blend.Material) scenemodel.Part {
	name := "default"
	if mt != nil {
		name = mt.Name
	}
	if p, ok := l.parts[name]; ok {
		return p
	}
	mat := scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.5, DoubleSided: true}
	if mt != nil {
		mat.BaseColor = math3d.Vec4{X: mt.BaseColor[0], Y: mt.BaseColor[1], Z: mt.BaseColor[2], W: 1}
		mat.Metallic, mat.Roughness, mat.DoubleSided = mt.Metallic, mt.Roughness, mt.DoubleSided
	}
	p := scenemodel.Part{Material: mat, MaterialID: l.next}
	l.next++
	l.parts[name] = p
	return p
}

// source is one mesh of the model, a drawable, that a joined mesh holds.
type source struct {
	d *scenemodel.Drawable
	// mesh is the joined mesh.
	mesh *blend.Mesh
	// parts are the indices of the drawable's parts that were joined.
	parts []int
	// uvs and colors count the UV sets and colour sets of the parts, and custom names their other attributes.
	uvs, colors int
	custom      []string
	skinned     bool
	// morphs names the morph targets, and morphNormals says whether they turn the normals too.
	morphs       []string
	morphNormals bool
	// verts are the vertices of the joined mesh that came from it.
	verts []int32
}

// joined is a model as one mesh a graph runs on, in metres with Z up, and what each part of it came from.
type joined struct {
	mesh    *blend.Mesh
	sources []*source
	// targets counts the morph targets of the source that has the most.
	targets int
	notes   []Note
}

// corner is what the joined mesh keeps of one corner of a face.
type corner struct {
	normal math3d.Vec3
	uvs    [][2]float32
	colors [][4]float32
}

// join makes one mesh of the parts of b that match part, shell giving it the version of the file it goes in. Vertices split only for their normals, UVs or colours become one again, as a graph that extrudes, smooths or bevels needs them.
func join(b *scenemodel.Built, part string, shell *blend.Mesh, lib *library) (*joined, error) {
	j := &joined{mesh: shell.Derive(blend.Derived{})}
	m := j.mesh
	m.FaceOffsets = []int32{0}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	index := map[string]int32{}
	groups := map[string]int{}
	var corners []corner
	var faceSource []int32
	var morphs [][]math3d.Vec3 // by target and vertex, in the model's frame
	type custom struct {
		name  string
		comps int
		vals  []float32
	}
	var customs []*custom
	slots := map[string]int32{}
	uvs, colors := 0, 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var s *source
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 || !meshformula.Matches(d, pi, part) {
				continue
			}
			if d.Instances != nil {
				j.notes = append(j.notes, Note{Target: d.Node.Name, Detail: "is drawn many times by GPU instancing and goes past the graph as it is"})
				break
			}
			if s == nil {
				s = &source{d: d, mesh: m}
				j.sources = append(j.sources, s)
			}
			s.parts = append(s.parts, pi)
			mats := scenecore5.RestVertexMatrices(d, p, jms)
			ms := d.MorphTargets(pi)
			if s.morphs == nil {
				for _, t := range ms {
					s.morphs = append(s.morphs, t.Name)
					s.morphNormals = s.morphNormals || t.Normals != nil
				}
			}
			for len(morphs) < len(ms) {
				morphs = append(morphs, make([]math3d.Vec3, len(m.Positions)))
			}
			sets := uvSets(&p.Mesh)
			cols := colorSets(p)
			s.uvs, s.colors = max(s.uvs, len(sets)), max(s.colors, len(cols))
			uvs, colors = max(uvs, len(sets)), max(colors, len(cols))
			skinned := d.Skin != nil && p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n
			s.skinned = s.skinned || skinned
			// Each vertex of the part goes to the joined vertex at its place that moves as it does.
			to := make([]int32, n)
			key := make([]byte, 0, 128)
			for v, pos := range p.Mesh.Positions {
				mat := mats(v)
				at := mat.TransformPoint(pos)
				q := scenecore5.QuantizeWorld(at)
				key = fmt.Appendf(key[:0], "%d %v", len(j.sources), q)
				var ws []blend.Weight
				if skinned {
					w := p.Skin.Weights[v]
					for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
						ji := int(p.Skin.Joints[v][k])
						if x <= 0 || ji >= len(d.Skin.Joints) || d.Skin.Joints[ji] == nil {
							continue
						}
						name := d.Skin.Joints[ji].Name
						g, ok := groups[name]
						if !ok {
							g = len(m.VertexGroups)
							groups[name] = g
							m.VertexGroups = append(m.VertexGroups, name)
						}
						if at := slices.IndexFunc(ws, func(w blend.Weight) bool { return w.Group == g }); at >= 0 {
							ws[at].Weight += x
						} else {
							ws = append(ws, blend.Weight{Group: g, Weight: x})
						}
					}
					slices.SortFunc(ws, func(a, b blend.Weight) int { return a.Group - b.Group })
					for _, w := range ws {
						key = binary.LittleEndian.AppendUint32(key, uint32(w.Group))
						key = binary.LittleEndian.AppendUint32(key, uint32(math.Round(float64(w.Weight)*1e4)))
					}
				}
				deltas := make([]math3d.Vec3, len(ms))
				for t := range ms {
					if v < len(ms[t].Positions) {
						deltas[t] = mat.TransformDir(ms[t].Positions[v])
						key = fmt.Append(key, scenecore5.QuantizeWorld(deltas[t]))
					}
				}
				i, ok := index[string(key)]
				if !ok {
					i = int32(len(m.Positions))
					index[string(key)] = i
					m.Positions = append(m.Positions, zUp(at))
					m.Weights = append(m.Weights, ws)
					for t := range morphs {
						var by math3d.Vec3
						if t < len(deltas) {
							by = deltas[t]
						}
						morphs[t] = append(morphs[t], by)
					}
					s.verts = append(s.verts, i)
				}
				to[v] = i
			}
			slot, ok := slots[lib.name(b, p)]
			if !ok {
				slot = int32(len(slots))
				slots[lib.name(b, p)] = slot
			}
			var attrs []*custom
			for _, name := range sortedCustom(&p.Mesh) {
				a := p.Mesh.Custom[name]
				if a.Components > 4 {
					j.notes = append(j.notes, Note{Target: d.Node.Name, Detail: fmt.Sprintf("the matrix attribute %s does not go through the graph and is left out", name)})
					continue
				}
				if !slices.Contains(s.custom, name) {
					s.custom = append(s.custom, name)
				}
				at := slices.IndexFunc(customs, func(c *custom) bool { return c.name == name })
				if at < 0 {
					customs = append(customs, &custom{name: name, comps: a.Components})
					at = len(customs) - 1
				}
				if customs[at].comps == a.Components {
					attrs = append(attrs, customs[at])
				}
			}
			for _, v := range p.Mesh.Indices {
				if int(v) >= n {
					return nil, fmt.Errorf("%s: a triangle names vertex %d, which the mesh does not have", d.Node.Name, v)
				}
			}
			for _, face := range wholeFaces(&p.Mesh, to) {
				if mats(int(face[0])).Mat3().Det() < 0 {
					slices.Reverse(face[1:])
				}
				at := make([][3]float64, len(face))
				for i, v := range face {
					q := yUp(m.Positions[to[v]])
					at[i] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
				}
				nw := meshfaces.Newell(at)
				flat := math3d.Vec3{X: float32(nw[0]), Y: float32(nw[1]), Z: float32(nw[2])}.Norm()
				for _, fv := range face {
					v := int(fv)
					cn := corner{normal: flat}
					if v < len(p.Mesh.Normals) {
						if inv, ok := mats(v).Mat3().Inverse(); ok {
							if n := inv.Transpose().MulVec3(p.Mesh.Normals[v]); n.LenSq() > 0 {
								cn.normal = n.Norm()
							}
						}
					}
					for _, set := range sets {
						cn.uvs = append(cn.uvs, [2]float32{set[v].X, 1 - set[v].Y})
					}
					for _, set := range cols {
						c := set[v]
						cn.colors = append(cn.colors, [4]float32{c.X, c.Y, c.Z, c.W})
					}
					for _, c := range attrs {
						c.vals = append(c.vals, make([]float32, max(0, c.comps*len(corners)-len(c.vals)))...)
						c.vals = append(c.vals, p.Mesh.Custom[c.name].Data[v*c.comps:(v+1)*c.comps]...)
					}
					corners = append(corners, cn)
					m.CornerVerts = append(m.CornerVerts, to[v])
				}
				m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
				m.MaterialIndex = append(m.MaterialIndex, slot)
				faceSource = append(faceSource, int32(len(j.sources)))
			}
		}
	}
	if len(m.VertexGroups) == 0 {
		m.Weights = nil
	}
	m.Materials = make([]*blend.Material, len(slots))
	for name, i := range slots {
		m.Materials[i] = &blend.Material{Name: name, BaseColor: [4]float32{0.8, 0.8, 0.8, 1}, Roughness: 0.5}
	}
	m.Edges = edges(m)
	for i := range uvs {
		data := make([][2]float32, len(corners))
		for c := range corners {
			if i < len(corners[c].uvs) {
				data[c] = corners[c].uvs[i]
			}
		}
		m.UVs = append(m.UVs, blend.UVMap{Name: layerName(UVLayer, i), Data: data})
	}
	for i := range colors {
		data, vals := make([][4]float32, len(corners)), make([]float32, 0, 4*len(corners))
		for c := range corners {
			data[c] = [4]float32{1, 1, 1, 1}
			if i < len(corners[c].colors) {
				data[c] = corners[c].colors[i]
			}
			vals = append(vals, data[c][:]...)
		}
		name := layerName(ColorLayer, i)
		m.Colors = append(m.Colors, blend.ColorAttribute{Name: name, Corner: true, Data: data})
		m.Attributes = append(m.Attributes, blend.Attribute{Name: name, Domain: "corner", Type: "float_color", Components: 4, Values: vals})
	}
	for _, c := range customs {
		c.vals = append(c.vals, make([]float32, c.comps*len(corners)-len(c.vals))...)
		m.Attributes = append(m.Attributes, blend.Attribute{Name: c.name, Domain: "corner", Type: [...]string{"", "float", "float2", "float3", "float_color"}[c.comps], Components: c.comps, Values: c.vals})
	}
	normals := make([][3]float32, len(corners))
	for c := range corners {
		normals[c] = zUp(corners[c].normal)
	}
	shade(m, normals)
	j.targets = len(morphs)
	for t, by := range morphs {
		vals := make([]float32, 0, 3*len(by))
		for _, v := range by {
			d := zUp(v)
			vals = append(vals, d[:]...)
		}
		m.Attributes = append(m.Attributes, blend.Attribute{Name: fmt.Sprint(morphAttr, t), Domain: "point", Type: "float3", Components: 3, Values: vals})
	}
	src := make([]float32, len(faceSource))
	for f, s := range faceSource {
		src[f] = float32(s)
	}
	m.Attributes = append(m.Attributes, blend.Attribute{Name: sourceAttr, Domain: "face", Type: "int32", Components: 1, Values: src})
	return j, nil
}

// target returns the joined mesh with its vertices where morph target t has them.
func (j *joined) target(t int) *blend.Mesh {
	out := *j.mesh
	out.Positions = slices.Clone(j.mesh.Positions)
	name := fmt.Sprint(morphAttr, t)
	for _, a := range j.mesh.Attributes {
		if a.Name == name {
			for v := range out.Positions {
				for k := range 3 {
					out.Positions[v][k] += a.Values[3*v+k]
				}
			}
		}
	}
	return &out
}

func uvSets(m *render3d.Mesh) [][]math3d.Vec2 {
	var out [][]math3d.Vec2
	for _, s := range append([][]math3d.Vec2{m.UVs, m.UV2s}, m.ExtraUVs...) {
		if len(s) == len(m.Positions) {
			out = append(out, s)
		}
	}
	return out
}

func colorSets(p *scenemodel.Part) [][]math3d.Vec4 {
	var out [][]math3d.Vec4
	if c, ok := scenemesh.ReadPartLinearColors(p, &p.Mesh); ok {
		out = append(out, c)
	}
	for _, s := range p.Mesh.ExtraColors {
		if len(s) == len(p.Mesh.Positions) {
			out = append(out, s)
		}
	}
	return out
}

func sortedCustom(m *render3d.Mesh) []string {
	var out []string
	for name := range m.Custom {
		out = append(out, name)
	}
	slices.SortFunc(out, strings.Compare)
	return out
}

// wholeFaces returns the vertices around each face of m: its quads and n-gons, and its triangles. A face that has one of the joined vertices to names twice, which no graph can work on, goes in as those of its triangles that do not.
func wholeFaces(m *render3d.Mesh, to []int32) [][]uint32 {
	once := func(face []uint32) bool {
		for i, v := range face {
			for _, w := range face[:i] {
				if to[v] == to[w] {
					return false
				}
			}
		}
		return true
	}
	faces := meshfaces.Read(m)
	out := make([][]uint32, 0, faces.Len())
	for i := range faces.Len() {
		if face := faces.Corners(nil, i); once(face) {
			out = append(out, face)
			continue
		}
		for t, last := faces.Tris(i); t < last; t++ {
			if tri := faces.Triangle(t); once(tri[:]) {
				out = append(out, tri[:])
			}
		}
	}
	return out
}

func edgeKey(a, b int32) [2]int32 { return [2]int32{min(a, b), max(a, b)} }

// edges lists the edges of m's faces, each once, in the order they first appear.
func edges(m *blend.Mesh) [][2]int32 {
	seen := map[[2]int32]bool{}
	var out [][2]int32
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			d := c + 1
			if d == b {
				d = a
			}
			k := edgeKey(m.CornerVerts[c], m.CornerVerts[d])
			if !seen[k] {
				seen[k] = true
				out = append(out, [2]int32{m.CornerVerts[c], m.CornerVerts[d]})
			}
		}
	}
	return out
}

// shade gives m the sharp edges its corner normals show, and the normals themselves where its faces would not give them.
func shade(m *blend.Mesh, normals [][3]float32) {
	type use struct{ from, to int }
	uses := map[[2]int32][]use{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			d := c + 1
			if d == b {
				d = a
			}
			k := edgeKey(m.CornerVerts[c], m.CornerVerts[d])
			u := use{c, d}
			if m.CornerVerts[c] != k[0] {
				u = use{d, c}
			}
			uses[k] = append(uses[k], u)
		}
	}
	apart := func(a, b int) bool { return dot(normals[a], normals[b]) < customNormalCos }
	sharp := make([]bool, len(m.Edges))
	for e, v := range m.Edges {
		us := uses[edgeKey(v[0], v[1])]
		sharp[e] = len(us) == 2 && (apart(us[0].from, us[1].from) || apart(us[0].to, us[1].to))
	}
	if slices.Contains(sharp, true) {
		m.SharpEdges = sharp
	}
	own := false
	for c, n := range m.CornerNormals(blenderVersion) {
		if dot(n, normals[c]) < customNormalCos {
			own = true
			break
		}
	}
	if own {
		m.CustomNormalData, m.SharpEdges = m.TangentSpaceNormals(normals)
		vals := make([]float32, 0, 2*len(m.CustomNormalData))
		for _, n := range m.CustomNormalData {
			vals = append(vals, float32(n[0]), float32(n[1]))
		}
		m.Attributes = append(m.Attributes, blend.Attribute{Name: "custom_normal", Domain: "corner", Type: "int16_2d", Components: 2, Values: vals})
	}
	if m.SharpEdges != nil {
		vals := make([]float32, len(m.SharpEdges))
		for e, s := range m.SharpEdges {
			if s {
				vals[e] = 1
			}
		}
		m.Attributes = append(m.Attributes, blend.Attribute{Name: "sharp_edge", Domain: "edge", Type: "bool", Components: 1, Values: vals})
	}
}

func dot(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
