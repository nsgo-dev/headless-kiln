package sceneimport

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// blendCustom is one attribute of a mesh the importer writes as a glTF vertex attribute: its glTF name, format and components, and its values per element of its domain.
type blendCustom struct {
	name   string
	format render3d.VertexAttributeFormat
	comps  int
	domain string
	values []float32
}

// at returns the values the attribute gives corner c of face f.
func (a *blendCustom) at(m *blend.Mesh, f, c int) []float32 {
	i := c
	switch a.domain {
	case "point":
		i = int(m.CornerVerts[c])
	case "face":
		i = f
	}
	return a.values[i*a.comps : (i+1)*a.comps]
}

// The attributes Blender's sculpt mode keeps, which the importer writes as _FACE_SETS, a bitmask whose bit n-1 marks face set n that kiln mask -attr selects by, and _SCULPT_MASK.
const (
	faceSetAttr    = ".sculpt_face_set"
	sculptMaskAttr = ".sculpt_mask"
	// maxFaceSetBits is how many face sets _FACE_SETS can mark, as many as a float holds bits exactly.
	maxFaceSetBits = 24
)

// customAttributes lists the attributes of o's mesh m the importer writes as glTF vertex attributes, as Blender's glTF exporter writes them with its Attributes option on: each whose name starts with an underscore, named in upper case, booleans and integers as floats, byte colours as normalized unsigned shorts, and face and point values given to each corner; and the face sets and sculpt mask. It reports what it leaves out.
func (bi *blendImport) customAttributes(o *blend.Object, m *blend.Mesh) []blendCustom {
	var out []blendCustom
	taken := map[string]string{}
	add := func(a blend.Attribute, name string, format render3d.VertexAttributeFormat, values []float32) {
		if prev, ok := taken[name]; ok {
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the attribute %s is left out: its glTF name %s is taken by %s", a.Name, name, prev))
			return
		}
		taken[name] = a.Name
		values = bi.finiteFloats(o, a.Name, values)
		out = append(out, blendCustom{name: name, format: format, comps: a.Components, domain: a.Domain, values: values})
	}
	for _, a := range m.Attributes {
		switch {
		case a.Name == faceSetAttr && a.Domain == "face" && a.Type == "int32":
			bits := make([]float32, len(a.Values))
			var outside []int
			for f, id := range a.Values {
				if id >= 1 && id <= maxFaceSetBits {
					bits[f] = float32(uint32(1) << (int(id) - 1))
				} else if len(outside) < 3 {
					outside = append(outside, int(id))
				}
			}
			if outside != nil {
				bi.bd.drop("attribute", o.Name, fmt.Sprintf("face sets numbered outside 1 to %d, such as %v, are left out of _FACE_SETS", maxFaceSetBits, outside))
			}
			add(a, "_FACE_SETS", render3d.VertexAttributeFloat, bits)
			continue
		case a.Name == sculptMaskAttr && a.Domain == "point" && a.Type == "float":
			add(a, "_SCULPT_MASK", render3d.VertexAttributeFloat, a.Values)
			continue
		case !strings.HasPrefix(a.Name, "_"):
			continue
		}
		switch {
		case a.Domain == "edge":
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the edge attribute %s is left out: glTF has no edge attributes, and Blender's glTF exporter leaves it out too", a.Name))
		case a.Type == "string" || a.Type == "int16_2d" || a.Type == "int32_2d":
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the %s attribute %s is left out: Blender's glTF exporter has no glTF type for it and leaves it out too", a.Type, a.Name))
		case (a.Components < 1 || a.Components > 4) && a.Components != 16:
			// NSGo Game writes vertex attributes of one to four components, or 16 as a MAT4 (mesh3d.VertexAttribute).
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the %s attribute %s is left out: kiln writes vertex attributes of one to four components or a 4x4 matrix", a.Type, a.Name))
		case a.Type == "byte_color":
			add(a, strings.ToUpper(a.Name), render3d.VertexAttributeUnorm16, a.Values)
		default:
			add(a, strings.ToUpper(a.Name), render3d.VertexAttributeFloat, a.Values)
		}
	}
	return out
}

// customTable interns the attribute values of each corner, so the welder tells corners apart by one number.
type customTable struct {
	ids  map[string]int32
	rows [][]float32
	buf  []byte
}

// id returns the number of the values row, adding it the first time.
func (t *customTable) id(row []float32) int32 {
	t.buf = t.buf[:0]
	for _, v := range row {
		t.buf = binary.LittleEndian.AppendUint32(t.buf, math.Float32bits(v))
	}
	if id, ok := t.ids[string(t.buf)]; ok {
		return id
	}
	if t.ids == nil {
		t.ids = map[string]int32{}
	}
	id := int32(len(t.rows))
	t.ids[string(t.buf)] = id
	t.rows = append(t.rows, append([]float32(nil), row...))
	return id
}

// edgeMarks returns the creases, bevel weights and sharp marks, and the UV seams, of the edges of every mesh the scene draws, each named by its ends where the GLB puts them in the world, and reports vertex creases and bevel weights, which kiln's edge marks do not carry. It runs once the scene is built.
func (bi *blendImport) edgeMarks() ([]edgemarks.Edge, [][2][3]float64) {
	var marks []edgemarks.Edge
	var seams [][2][3]float64
	var walk func(n *ixNode)
	walk = func(n *ixNode) {
		for _, d := range n.draws {
			src, ok := bi.evaluated[d.mesh]
			if !ok || src.m.Edges == nil {
				continue
			}
			m := src.m
			ne := len(m.Edges)
			world := func(v int32) [3]float64 {
				p := m.Positions[v]
				q := [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
				if d.skin != nil && d.skin.bind != nil {
					return bi.bd.k.Point(d.skin.bind.Point(q))
				}
				w := n.node.LocalToWorld(bi.bd.point(q))
				return [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}
			val := func(xs []float32, e int) float64 {
				if len(xs) != ne {
					return 0
				}
				return float64(max(0, min(1, xs[e])))
			}
			for e, ev := range m.Edges {
				mk := edgemarks.Mark{Crease: val(m.EdgeCrease, e), BevelWeight: val(m.EdgeBevelWeight, e), Sharp: len(m.SharpEdges) == ne && m.SharpEdges[e]}
				seam := len(m.Seams) == ne && m.Seams[e]
				if mk.IsZero() && !seam {
					continue
				}
				a, b := world(ev[0]), world(ev[1])
				if a == b {
					continue
				}
				if !mk.IsZero() {
					marks = append(marks, edgemarks.Edge{A: a, B: b, Mark: mk})
				}
				if seam {
					seams = append(seams, [2][3]float64{a, b})
				}
			}
			for _, vs := range [][]float32{m.VertexCrease, m.VertexBevelWeight} {
				for _, x := range vs {
					if x != 0 {
						bi.bd.drop("edge_marks", src.o.Name, "vertex creases and bevel weights are left out: kiln's edge marks carry edges only")
						break
					}
				}
			}
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	for _, n := range bi.ix.roots {
		walk(n)
	}
	return marks, seams
}

// blendSource is the evaluated mesh a drawable was made from and its object.
type blendSource struct {
	o *blend.Object
	m *blend.Mesh
}

// lostMarks reports what the modifier md left out of the mesh: in's edge marks, seams or attributes that out no longer has.
func (bi *blendImport) lostMarks(o *blend.Object, md blend.Modifier, in, out *blend.Mesh) {
	var lost []string
	if (in.EdgeCrease != nil || in.EdgeBevelWeight != nil || in.VertexCrease != nil || in.VertexBevelWeight != nil) && out.EdgeCrease == nil && out.EdgeBevelWeight == nil && out.VertexCrease == nil && out.VertexBevelWeight == nil {
		lost = append(lost, "creases and bevel weights")
	}
	if in.Seams != nil && out.Seams == nil {
		lost = append(lost, "UV seams")
	}
	for _, a := range in.Attributes {
		if a.Name != faceSetAttr && a.Name != sculptMaskAttr && !strings.HasPrefix(a.Name, "_") {
			continue
		}
		found := false
		for _, b := range out.Attributes {
			if b.Name == a.Name {
				found = true
				break
			}
		}
		if !found {
			lost = append(lost, "attributes")
			break
		}
	}
	if lost != nil {
		bi.bd.drop("modifier", o.Name, fmt.Sprintf("the %s modifier %q does not carry the mesh's %s yet; the mesh after it is written without them", md.Kind, md.Name, strings.Join(lost, " and ")))
	}
}

// Geometry Nodes make infinite and not-a-number values easily, as by a division, and glTF holds neither. Blender's glTF exporter writes 0 for one in an attribute a mesh stores; kiln does so everywhere but in the positions of points and curves, whose points and curves it leaves out, and reports the attribute and how many values it changed.
//
// finite32 reports whether v is a value glTF holds.
func finite32(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

// finiteFloats returns v with 0 for each value that is not finite, reported as the attribute name of o; v itself when all are.
func (bi *blendImport) finiteFloats(o *blend.Object, name string, v []float32) []float32 {
	out, n := v, 0
	for i, x := range v {
		if finite32(x) {
			continue
		}
		if n == 0 {
			out = slices.Clone(v)
		}
		out[i] = 0
		n++
	}
	bi.reportNonFinite(o, name, n)
	return out
}

// finiteVectors is finiteFloats for a UV map's or a colour attribute's values.
func finiteVectors[T [2]float32 | [4]float32](bi *blendImport, o *blend.Object, name string, v []T) []T {
	out, n := v, 0
	for i := range v {
		for k := range len(v[i]) {
			if finite32(v[i][k]) {
				continue
			}
			if n == 0 {
				out = slices.Clone(v)
			}
			out[i][k] = 0
			n++
		}
	}
	bi.reportNonFinite(o, name, n)
	return out
}

func (bi *blendImport) reportNonFinite(o *blend.Object, name string, n int) {
	if n > 0 {
		bi.bd.drop("attribute", o.Name, fmt.Sprintf("%d values of the attribute %s are infinite or not a number, which glTF does not hold; they are written as 0", n, name))
	}
}

// finitePoints returns the points pc of o without those whose position is not finite, which it reports, and with 0 for every other value that is not; pc itself when all are finite.
func (bi *blendImport) finitePoints(o *blend.Object, pc *blend.PointCloud) *blend.PointCloud {
	out := *pc
	out.Radius = bi.finiteFloats(o, "radius", pc.Radius)
	out.Attributes = slices.Clone(pc.Attributes)
	for i, a := range out.Attributes {
		out.Attributes[i].Values = bi.finiteFloats(o, a.Name, a.Values)
	}
	var keep []int
	for i, p := range pc.Positions {
		if finite32(p[0]) && finite32(p[1]) && finite32(p[2]) {
			keep = append(keep, i)
		}
	}
	n := len(pc.Positions)
	if len(keep) == n {
		return &out
	}
	bi.bd.drop("point_cloud", o.Name, fmt.Sprintf("%d of %d points are left out: their position is infinite or not a number", n-len(keep), n))
	out.Positions, out.Radius = pick(pc.Positions, keep, n), pick(out.Radius, keep, n)
	for i, a := range out.Attributes {
		out.Attributes[i].Values = pick(a.Values, keep, n)
	}
	return &out
}

// pick returns the values of the elements keep of the n elements whose values v holds, as many for each; v itself when it does not hold them.
func pick[T any](v []T, keep []int, n int) []T {
	if n == 0 || len(v)%n != 0 {
		return v
	}
	per := len(v) / n
	out := make([]T, 0, len(keep)*per)
	for _, i := range keep {
		out = append(out, v[i*per:(i+1)*per]...)
	}
	return out
}

// finiteCurves returns the curves, of those whose points offsets bounds, that hold a finite position at every point, and their points, reporting the others as o's; whole is set when that is all of them.
func (bi *blendImport) finiteCurves(o *blend.Object, offsets []int32, positions [][3]float32) (curves, points []int, whole bool) {
	n := max(0, len(offsets)-1)
	for c := range n {
		first := len(points)
		for i := int(offsets[c]); i < int(offsets[c+1]); i++ {
			if p := positions[i]; !finite32(p[0]) || !finite32(p[1]) || !finite32(p[2]) {
				points = points[:first]
				first = -1
				break
			}
			points = append(points, i)
		}
		if first >= 0 {
			curves = append(curves, c)
		}
	}
	if len(curves) < n {
		bi.bd.drop("curves", o.Name, fmt.Sprintf("%d of %d curves are left out: the position of a point of theirs is infinite or not a number", n-len(curves), n))
	}
	return curves, points, len(curves) == n
}
