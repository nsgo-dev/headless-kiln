package blend

// The generate and deform modifiers kiln evaluates itself. This file was written from the Blender manual (Modeling > Modifiers > Generate > Mirror, Array, Weld and Edge Split, and Deform > Displace), from the settings' stored values observed by saving files from Blender's Python API, and from the meshes Blender evaluates for the fixtures, without reference to Blender's source code.
//
// Each evaluator takes the mesh the modifiers before it made and returns a new one, leaving its input as it was, and returns an error for a setting it does not cover so that the importer can report the modifier and go on without it.

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Modifiers evaluates a modifier on an object's mesh by its kind (Modifier.Kind): mirror, array, weld, edge split and displace; triangulate, mask, normal edit and weighted normal; vertex weight edit, mix and proximity; data transfer, UV project and UV warp; and geometry nodes that are the Smooth by Angle asset.
var Modifiers = map[string]func(o *Object, m *Mesh, md Modifier) (*Mesh, error){
	"mirror":            mirrorModifier,
	"array":             arrayModifier,
	"weld":              weldModifier,
	"edgesplit":         edgeSplitModifier,
	"displace":          displaceModifier,
	"triangulate":       triangulateModifier,
	"mask":              maskModifier,
	"normaledit":        normalEditModifier,
	"weightednormal":    weightedNormalModifier,
	"weightvgedit":      weightEditModifier,
	"weightvgmix":       weightMixModifier,
	"weightvgproximity": weightProximityModifier,
	"datatransfer":      dataTransferModifier,
	"uvproject":         uvProjectModifier,
	"uvwarp":            uvWarpModifier,
	"nodes":             nodesModifier,
}

// Stored settings, as saving a file from Blender with each option set shows them.
const (
	// MirrorModifierData.flag
	mirrorClip   = 1
	mirrorU      = 2
	mirrorV      = 4
	mirrorAxisX  = 8
	mirrorGroups = 64
	mirrorNoWeld = 128
	mirrorUDIM   = 16384
	// mirrorBisectX and mirrorBisectFlipX, shifted left by the axis, bisect along and flip the kept side of each axis' plane.
	mirrorBisectX     = 256
	mirrorBisectFlipX = 2048

	// ArrayModifierData.offset_type
	arrayConstant = 1
	arrayRelative = 2
	arrayObject   = 4
	// ArrayModifierData.flags
	arrayMerge    = 1
	arrayMergeCap = 2
	// ArrayModifierData.fit_type
	arrayFitCount  = 0
	arrayFitLength = 1
	arrayFitCurve  = 2

	// WeldModifierData.mode and flag
	weldConnected   = 1
	weldInvertGroup = 1
	weldLooseEdges  = 2

	// EdgeSplitModifierData.flags
	splitByAngle = 2
	splitBySharp = 4

	// DisplaceModifierData.direction, space and flag
	displaceNormal       = 3
	displaceRGB          = 4
	displaceCustomNormal = 5
	displaceGlobal       = 1
	displaceInvertGroup  = 1
)

// errCustomNormals is returned by a modifier that changes a mesh's topology when the mesh has custom normals, which it does not carry over.
var errCustomNormals = errors.New("the mesh's custom normals are not carried through it")

func (m *Mesh) hasCustomNormals() bool {
	return len(m.CustomNormals) > 0 || len(m.CustomNormalData) > 0
}

// groupNames names the vertex groups m's weights index: the mesh's own from Blender 3.0, else the object's.
func groupNames(o *Object, m *Mesh) []string {
	if len(m.VertexGroups) > 0 {
		return m.VertexGroups
	}
	return o.VertexGroups
}

// groupWeights returns each vertex's weight in the named vertex group, and false when there is no such group.
func groupWeights(o *Object, m *Mesh, name string) ([]float64, bool) {
	g := slices.Index(groupNames(o, m), name)
	if g < 0 {
		return nil, false
	}
	out := make([]float64, len(m.Positions))
	for v := range out {
		if v < len(m.Weights) {
			for _, w := range m.Weights[v] {
				if w.Group == g {
					out[v] = float64(w.Weight)
				}
			}
		}
	}
	return out, true
}

// shell returns a mesh with m's settings and none of its geometry.
func (m *Mesh) shell() *Mesh {
	return &Mesh{Name: m.Name, AutoSmooth: m.AutoSmooth, AutoSmoothAngle: m.AutoSmoothAngle, VertexGroups: m.VertexGroups, KeyAnim: m.KeyAnim, Materials: m.Materials, Value: m.Value, version: m.version}
}

// meshCopy is one copy of a mesh that join makes: its vertices moved by xf, its faces turned over when flip is set, its UVs by uv, and its weights moved from each group to group[g] when group is set.
type meshCopy struct {
	xf    Mat4
	flip  bool
	uv    func(uv [2]float32) [2]float32
	group []int
}

func xfPoint(xf Mat4, p [3]float32) [3]float32 {
	q := xf.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
	return [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
}

// Copies returns the copies of m moved by each of xfs one after another, as the Array modifier joins its copies (join): copy k's vertex v is vertex k*len(m.Positions)+v, and so on for its edges, faces and corners, with its UVs, colours, weights, shape keys, creases, bevel weights and seams.
func (m *Mesh) Copies(xfs []Mat4) *Mesh {
	copies := make([]meshCopy, len(xfs))
	for k, xf := range xfs {
		copies[k].xf = xf
	}
	return m.join(copies)
}

// join returns the copies of m one after another: copy k's vertex v is vertex k*len(m.Positions)+v, and so on for its edges, faces and corners.
func (m *Mesh) join(copies []meshCopy) *Mesh {
	out := m.shell()
	nv, nc := len(m.Positions), len(m.CornerVerts)
	for k, cp := range copies {
		base := int32(k * nv)
		for _, p := range m.Positions {
			out.Positions = append(out.Positions, xfPoint(cp.xf, p))
		}
		for _, e := range m.Edges {
			out.Edges = append(out.Edges, [2]int32{e[0] + base, e[1] + base})
		}
		out.SharpEdges, out.Seams = append(out.SharpEdges, m.SharpEdges...), append(out.Seams, m.Seams...)
		out.EdgeCrease, out.EdgeBevelWeight = append(out.EdgeCrease, m.EdgeCrease...), append(out.EdgeBevelWeight, m.EdgeBevelWeight...)
		out.VertexCrease, out.VertexBevelWeight = append(out.VertexCrease, m.VertexCrease...), append(out.VertexBevelWeight, m.VertexBevelWeight...)
		if m.SharpFaces != nil {
			out.SharpFaces = append(out.SharpFaces, m.SharpFaces...)
		}
		if m.MaterialIndex != nil {
			out.MaterialIndex = append(out.MaterialIndex, m.MaterialIndex...)
		}
		// order lists the source corners in the order the copy writes them: a turned-over face keeps its first corner and runs the rest backwards.
		order := make([]int, 0, nc)
		for f := range m.Faces() {
			a, b := m.Face(f)
			out.FaceOffsets = append(out.FaceOffsets, int32(k*nc+a))
			if !cp.flip {
				for c := a; c < b; c++ {
					order = append(order, c)
				}
				continue
			}
			order = append(order, a)
			for c := b - 1; c > a; c-- {
				order = append(order, c)
			}
		}
		for _, c := range order {
			out.CornerVerts = append(out.CornerVerts, m.CornerVerts[c]+base)
		}
		if k == 0 {
			out.UVs = make([]UVMap, len(m.UVs))
			for i, uv := range m.UVs {
				out.UVs[i].Name = uv.Name
			}
			out.Colors = make([]ColorAttribute, len(m.Colors))
			for i, c := range m.Colors {
				out.Colors[i] = ColorAttribute{Name: c.Name, Corner: c.Corner}
			}
			out.ShapeKeys = make([]ShapeKey, len(m.ShapeKeys))
			for i, sk := range m.ShapeKeys {
				out.ShapeKeys[i] = ShapeKey{Name: sk.Name, Value: sk.Value, Relative: sk.Relative, Mute: sk.Mute, SliderMin: sk.SliderMin, SliderMax: sk.SliderMax, VertexGroup: sk.VertexGroup, Frame: sk.Frame, Interp: sk.Interp}
			}
		}
		for i, uv := range m.UVs {
			for _, c := range order {
				x := uv.Data[c]
				if cp.uv != nil {
					x = cp.uv(x)
				}
				out.UVs[i].Data = append(out.UVs[i].Data, x)
			}
		}
		for i, col := range m.Colors {
			if col.Corner {
				for _, c := range order {
					out.Colors[i].Data = append(out.Colors[i].Data, col.Data[c])
				}
			} else {
				out.Colors[i].Data = append(out.Colors[i].Data, col.Data...)
			}
		}
		for i, sk := range m.ShapeKeys {
			for _, p := range sk.Positions {
				out.ShapeKeys[i].Positions = append(out.ShapeKeys[i].Positions, xfPoint(cp.xf, p))
			}
		}
		if m.Weights != nil {
			for _, ws := range m.Weights {
				var moved []Weight
				for _, w := range ws {
					if cp.group != nil && w.Group >= 0 && w.Group < len(cp.group) {
						w.Group = cp.group[w.Group]
					}
					moved = append(moved, w)
				}
				out.Weights = append(out.Weights, moved)
			}
		}
	}
	if len(m.FaceOffsets) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	return out
}

// weld merges vertices: each vertex v goes into vertex into[v], which goes into itself. A merged vertex keeps its own position, weights, colours, shape key positions, crease and bevel weight when keep is set, else takes the mean of the vertices merged into it. Edges that come to join the same two vertices become one, which keeps the first's sharp mark, seam, crease and bevel weight when keep is set, else is sharp or a seam where any of them is and takes the mean of their creases and bevel weights. Faces lose the corners that come to repeat the vertex before them, and a face left with fewer than three corners, or with the same vertices as a face before it, is removed.
func (m *Mesh) weld(into []int32, keep bool) *Mesh {
	out := m.shell()
	newIndex := make([]int32, len(m.Positions))
	count := make([]int, len(m.Positions))
	for v := range m.Positions {
		if into[v] == int32(v) {
			newIndex[v] = int32(len(out.Positions))
			out.Positions = append(out.Positions, [3]float32{})
		}
	}
	// from says whether a vertex's values count towards its merged vertex.
	from := func(v int) bool { return !keep || into[v] == int32(v) }
	for v, r := range into {
		newIndex[v] = newIndex[r]
		if from(v) {
			count[newIndex[v]]++
		}
	}
	n := len(out.Positions)
	mean := func(dst [][3]float32, src [][3]float32) {
		sum := make([][3]float64, n)
		for v, p := range src {
			if !from(v) {
				continue
			}
			t := newIndex[v]
			for i := range 3 {
				sum[t][i] += float64(p[i])
			}
		}
		for t := range dst {
			for i := range 3 {
				dst[t][i] = float32(sum[t][i] / float64(count[t]))
			}
		}
	}
	mean(out.Positions, m.Positions)
	for _, sk := range m.ShapeKeys {
		k := ShapeKey{Name: sk.Name, Value: sk.Value, Relative: sk.Relative, Mute: sk.Mute, SliderMin: sk.SliderMin, SliderMax: sk.SliderMax, VertexGroup: sk.VertexGroup, Frame: sk.Frame, Interp: sk.Interp, Positions: make([][3]float32, n)}
		mean(k.Positions, sk.Positions)
		out.ShapeKeys = append(out.ShapeKeys, k)
	}
	if m.Weights != nil {
		sums := make([]map[int]float64, n)
		for v, ws := range m.Weights {
			if !from(v) {
				continue
			}
			t := newIndex[v]
			for _, w := range ws {
				if sums[t] == nil {
					sums[t] = map[int]float64{}
				}
				sums[t][w.Group] += float64(w.Weight)
			}
		}
		out.Weights = make([][]Weight, n)
		for t, s := range sums {
			groups := make([]int, 0, len(s))
			for g := range s {
				groups = append(groups, g)
			}
			slices.Sort(groups)
			for _, g := range groups {
				out.Weights[t] = append(out.Weights[t], Weight{Group: g, Weight: float32(s[g] / float64(count[t]))})
			}
		}
	}
	// kept lists, for each corner of the kept faces, the source corners that run into it: a run of a face's corners on one merged vertex becomes one corner with their mean UVs and colours.
	var kept [][]int
	seen := map[string]bool{}
	vertOf := func(c int) int32 { return newIndex[m.CornerVerts[c]] }
	for f := range m.Faces() {
		a, b := m.Face(f)
		var cs [][]int
		for c := a; c < b; c++ {
			if last := len(cs) - 1; last >= 0 && vertOf(cs[last][0]) == vertOf(c) {
				cs[last] = append(cs[last], c)
				continue
			}
			cs = append(cs, []int{c})
		}
		if last := len(cs) - 1; last > 0 && vertOf(cs[last][0]) == vertOf(cs[0][0]) {
			cs[0] = append(cs[last], cs[0]...)
			cs = cs[:last]
		}
		if len(cs) < 3 {
			continue
		}
		vs := make([]int32, len(cs))
		for i, run := range cs {
			vs[i] = vertOf(run[0])
		}
		slices.Sort(vs)
		key := fmt.Sprint(vs)
		if seen[key] {
			continue
		}
		seen[key] = true
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		for _, run := range cs {
			out.CornerVerts = append(out.CornerVerts, vertOf(run[0]))
			kept = append(kept, run)
		}
		if m.SharpFaces != nil {
			out.SharpFaces = append(out.SharpFaces, m.SharpFaces[f])
		}
		if m.MaterialIndex != nil {
			out.MaterialIndex = append(out.MaterialIndex, m.MaterialIndex[f])
		}
	}
	if len(out.FaceOffsets) > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
	}
	for _, uv := range m.UVs {
		u := UVMap{Name: uv.Name, Data: make([][2]float32, len(kept))}
		for i, run := range kept {
			var sum [2]float64
			for _, c := range run {
				sum[0] += float64(uv.Data[c][0])
				sum[1] += float64(uv.Data[c][1])
			}
			u.Data[i] = [2]float32{float32(sum[0] / float64(len(run))), float32(sum[1] / float64(len(run)))}
		}
		out.UVs = append(out.UVs, u)
	}
	for _, col := range m.Colors {
		c := ColorAttribute{Name: col.Name, Corner: col.Corner}
		if col.Corner {
			c.Data = make([][4]float32, len(kept))
			for i, run := range kept {
				var sum [4]float64
				for _, k := range run {
					for j := range 4 {
						sum[j] += float64(col.Data[k][j])
					}
				}
				for j := range 4 {
					c.Data[i][j] = float32(sum[j] / float64(len(run)))
				}
			}
		} else {
			sum := make([][4]float64, n)
			for v, x := range col.Data {
				if !from(v) {
					continue
				}
				for i := range 4 {
					sum[newIndex[v]][i] += float64(x[i])
				}
			}
			c.Data = make([][4]float32, n)
			for t := range sum {
				for i := range 4 {
					c.Data[t][i] = float32(sum[t][i] / float64(count[t]))
				}
			}
		}
		out.Colors = append(out.Colors, c)
	}
	floats := func(src []float32) []float32 {
		if src == nil {
			return nil
		}
		sum := make([]float64, n)
		for v, x := range src {
			if from(v) {
				sum[newIndex[v]] += float64(x)
			}
		}
		dst := make([]float32, n)
		for t := range dst {
			dst[t] = float32(sum[t] / float64(count[t]))
		}
		return dst
	}
	out.VertexCrease, out.VertexBevelWeight = floats(m.VertexCrease), floats(m.VertexBevelWeight)
	if m.Edges != nil {
		at := map[[2]int32]int{}
		// runs lists, for each edge of the result, the edges of m whose marks it takes.
		var runs [][]int
		for e, ev := range m.Edges {
			a, b := newIndex[ev[0]], newIndex[ev[1]]
			if a == b {
				continue
			}
			k := edgeKey(a, b)
			if i, ok := at[k]; ok {
				if !keep {
					runs[i] = append(runs[i], e)
				}
				continue
			}
			at[k] = len(out.Edges)
			out.Edges = append(out.Edges, [2]int32{a, b})
			runs = append(runs, []int{e})
		}
		out.SharpEdges, out.Seams = anyOf(m.SharpEdges, runs), anyOf(m.Seams, runs)
		out.EdgeCrease, out.EdgeBevelWeight = meanOf(m.EdgeCrease, runs), meanOf(m.EdgeBevelWeight, runs)
	}
	return out
}

// anyOf is, for each run of indices into s, whether any of its elements is set, nil for a nil s.
func anyOf(s []bool, runs [][]int) []bool {
	if s == nil {
		return nil
	}
	out := make([]bool, len(runs))
	for i, run := range runs {
		out[i] = slices.ContainsFunc(run, func(j int) bool { return s[j] })
	}
	return out
}

// meanOf is, for each run of indices into s, the mean of its elements, nil for a nil s.
func meanOf(s []float32, runs [][]int) []float32 {
	if s == nil {
		return nil
	}
	out := make([]float32, len(runs))
	for i, run := range runs {
		sum := 0.0
		for _, j := range run {
			sum += float64(s[j])
		}
		out[i] = float32(sum / float64(len(run)))
	}
	return out
}

// pointGrid finds points near a query point by hashing them into cubes the size of the search distance.
type pointGrid struct {
	size  float64
	cells map[[3]int64][]int32
	pts   [][3]float32
}

func newPointGrid(pts [][3]float32, size float64) *pointGrid {
	g := &pointGrid{size: max(size, 1e-6), cells: map[[3]int64][]int32{}, pts: pts}
	return g
}

func (g *pointGrid) cell(p [3]float32) [3]int64 {
	return [3]int64{int64(math.Floor(float64(p[0]) / g.size)), int64(math.Floor(float64(p[1]) / g.size)), int64(math.Floor(float64(p[2]) / g.size))}
}

func (g *pointGrid) add(i int32) {
	c := g.cell(g.pts[i])
	g.cells[c] = append(g.cells[c], i)
}

func dist3(a, b [3]float32) float64 {
	dx, dy, dz := float64(a[0]-b[0]), float64(a[1]-b[1]), float64(a[2]-b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// near calls fn for every added point within dist of p.
func (g *pointGrid) near(p [3]float32, dist float64, fn func(i int32, d float64)) {
	c := g.cell(p)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, i := range g.cells[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					if d := dist3(g.pts[i], p); d <= dist {
						fn(i, d)
					}
				}
			}
		}
	}
}

// nearest returns the added point closest to p within dist, the lowest index among equals, or -1.
func (g *pointGrid) nearest(p [3]float32, dist float64) int32 {
	best, bd := int32(-1), math.Inf(1)
	g.near(p, dist, func(i int32, d float64) {
		if d < bd || (d == bd && i < best) {
			best, bd = i, d
		}
	})
	return best
}

// mergeSets is a union-find over vertices whose representative is the lowest vertex of each set.
type mergeSets []int32

func newMergeSets(n int) mergeSets {
	s := make(mergeSets, n)
	for i := range s {
		s[i] = int32(i)
	}
	return s
}

func (s mergeSets) find(v int32) int32 {
	for s[v] != v {
		s[v] = s[s[v]]
		v = s[v]
	}
	return v
}

func (s mergeSets) union(a, b int32) {
	ra, rb := s.find(a), s.find(b)
	if ra != rb {
		s[max(ra, rb)] = min(ra, rb)
	}
}

// into merges v's set into target's, whose root stays the root.
func (s mergeSets) into(v, target int32) {
	if rv, rt := s.find(v), s.find(target); rv != rt {
		s[rv] = rt
	}
}

func (s mergeSets) roots() []int32 {
	out := make([]int32, len(s))
	for v := range s {
		out[v] = s.find(int32(v))
	}
	return out
}

// mirrorModifier mirrors the mesh across its object's X, Y and Z planes in turn, or those of the mirror object, each time first cutting away what lies on the plane's negative side when that axis bisects (its positive side when it flips), then adding a turned-over copy of what is there and merging each vertex with its own mirror image when they are within the merge distance. Bisect applies only to the axes that mirror, as Blender's evaluated meshes show.
func mirrorModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&mirrorUDIM != 0 {
		return nil, errors.New("UDIM-aware UV mirroring is not evaluated")
	}
	if m.hasCustomNormals() {
		return nil, errCustomNormals
	}
	var axes [3]bool
	for a := range 3 {
		axes[a] = flag&(mirrorAxisX<<a) != 0
	}
	if axes == [3]bool{} {
		// Files from before the axis flags name a single axis.
		if a := v.Int("axis"); a >= 0 && a < 3 {
			axes[a] = true
		}
	}
	// frame takes the object's space to the mirror's: the identity, or the mirror object's space seen from the object.
	frame, back := Identity(), Identity()
	// planes are the mirror planes bisect cuts along, in the object's space.
	planes := [3]bisectPlane{{normal: [3]float64{1, 0, 0}}, {normal: [3]float64{0, 1, 0}}, {normal: [3]float64{0, 0, 1}}}
	if mo := md.Objects["mirror_ob"]; mo != nil {
		inv, ok := o.World.Inverse()
		if !ok {
			return nil, errors.New("the object's transform cannot be inverted")
		}
		back = inv.Mul(mo.World)
		if frame, ok = back.Inverse(); !ok {
			return nil, errors.New("the mirror object's transform cannot be inverted")
		}
		planes = mirrorPlanes(o.World, mo.World, back)
	}
	flipOffset, copyOffset := v.Floats("uv_offset"), v.Floats("uv_offset_copy")
	uv := func(x [2]float32) [2]float32 {
		for i, bit := range []int64{mirrorU, mirrorV} {
			if flag&bit != 0 {
				x[i] = float32(1 + at(flipOffset, i) - float64(x[i]))
			}
			x[i] += float32(at(copyOffset, i))
		}
		return x
	}
	var group []int
	if flag&mirrorGroups != 0 {
		names := groupNames(o, m)
		group = make([]int, len(names))
		for g, name := range names {
			group[g] = g
			if f := slices.Index(names, FlipSideName(name)); f >= 0 {
				group[g] = f
			}
		}
	}
	tol, cut := v.Float("tolerance"), v.Float("bisect_threshold")
	// byteColours names the colour attributes stored as bytes, which bisect mixes in their sRGB bytes; the meshes join makes carry no generic attributes to tell them by.
	byteColours := map[string]bool{}
	for _, a := range m.Attributes {
		if a.Type == "byte_color" {
			byteColours[a.Name] = true
		}
	}
	out := m
	for a := range 3 {
		if !axes[a] {
			continue
		}
		if flag&(mirrorBisectX<<a) != 0 {
			out = out.bisect(planes[a], cut, flag&(mirrorBisectFlipX<<a) != 0, byteColours)
		}
		s := Identity()
		s[a*5] = -1
		xf := back.Mul(s).Mul(frame)
		n := len(out.Positions)
		out = out.join([]meshCopy{{xf: Identity()}, {xf: xf, flip: xf.Det3() < 0, uv: uv, group: group}})
		if flag&mirrorNoWeld != 0 {
			continue
		}
		into := make([]int32, len(out.Positions))
		merged := false
		for i := range into {
			into[i] = int32(i)
		}
		for i := range n {
			if dist3(out.Positions[i], out.Positions[n+i]) <= tol {
				into[n+i] = int32(i)
				merged = true
			}
		}
		if merged {
			out = out.weld(into, false)
		}
	}
	if out == m {
		return m, nil
	}
	return out, nil
}

// bisectSource is where a vertex or corner of a bisected mesh takes its values from: element a's, or, for a cut, a's and b's mixed t of the way from a to b.
type bisectSource struct {
	a, b int32
	t    float64
}

// bisectPlane is a plane through point, its distance function the dot product of normal with a point's offset from it: the distance along normal scaled by normal's length.
type bisectPlane struct {
	point, normal [3]float64
}

// mirrorPlanes returns the planes through the mirror object's origin, in the object's space, of the mirror object's axes, given the object's and mirror object's world transforms and the mirror's transform in the object's space. As Blender's evaluated meshes show it, the distance a vertex is held to the bisect threshold by is its distance from the plane in world space times the mirror object's scale along the axis, divided by the square of the object's largest scale; without a mirror object it is the plain distance in the object's space.
func mirrorPlanes(world, mirror, back Mat4) [3]bisectPlane {
	axis := func(m Mat4, i int) [3]float64 { return [3]float64{m[4*i], m[4*i+1], m[4*i+2]} }
	var scale2 float64
	for i := range 3 {
		scale2 = max(scale2, dot3(axis(world, i), axis(world, i)))
	}
	var planes [3]bisectPlane
	for a := range planes {
		planes[a].point = [3]float64{back[12], back[13], back[14]}
		for i := range 3 {
			planes[a].normal[i] = dot3(axis(world, i), axis(mirror, a)) / scale2
		}
	}
	return planes
}

// bisect cuts m along plane pl, keeping what lies on the side its normal points to, or the other side when flip is set; byteColours names the colour attributes stored as bytes. As Blender's evaluated meshes show it: a vertex whose distance from the plane, by pl's distance function, is under thr moves onto it along its normal and stays, and one further away on the other side goes, with its edges and faces. Each edge from a vertex kept off the plane to one that goes is cut where it crosses the plane, the cut vertices following the kept ones in the order of their edges, their weights, point colours, creases, bevel weights and shape key positions mixed along the edge and their corners' UVs and colours along the face's side. A face across the plane keeps the parts of it on the kept side, closed along the plane: the cuts and vertices on the plane that bound the runs of corners kept, taken in their order along the plane, are joined in pairs, so a face crossing more than twice can keep several parts, or one with several sides on the plane. Each part starts at its earliest corner in the face, a cut counting at its side, and the parts follow their faces' order; Blender's own order of faces and of their first corners differs. The edges are Blender's in its order, on which the next axis' cuts depend: those kept whole and the halves of cut edges whose second vertex is kept, in the order of their edges, then the other kept halves, then the sides the parts close along the plane, face by face in the reverse of the order the edges, in turn, reach the faces to cut, an edge reaching its faces from the last. An edge kept whole or in half keeps its sharp mark, seam, crease and bevel weight, and a side along the plane has none.
func (m *Mesh) bisect(pl bisectPlane, thr float64, flip bool, byteColours map[string]bool) *Mesh {
	n := pl.normal
	l2 := dot3(n, n)
	if l2 == 0 {
		return m
	}
	nv := len(m.Positions)
	dist := make([]float64, nv)
	side := make([]int8, nv)
	for v := range m.Positions {
		dist[v] = dot3(n, sub3(m.pos(int32(v)), pl.point))
		switch {
		case math.Abs(dist[v]) < thr:
		case (dist[v] > 0) != flip:
			side[v] = 1
		default:
			side[v] = -1
		}
	}
	// snap moves vertices on the plane onto it.
	snap := [3]float64{n[0] / l2, n[1] / l2, n[2] / l2}
	crosses := func(u, w int32) bool { return side[u]*side[w] < 0 }
	index := make([]int32, nv)
	var verts []bisectSource
	for v := range nv {
		index[v] = -1
		if side[v] >= 0 {
			index[v] = int32(len(verts))
			verts = append(verts, bisectSource{int32(v), int32(v), 0})
		}
	}
	cuts := map[[2]int32]int32{}
	// cutOf returns the vertex cut from the edge from u to w, adding it the first time, and how far along the edge it is.
	cutOf := func(u, w int32) (int32, float64) {
		t := dist[u] / (dist[u] - dist[w])
		k := edgeKey(u, w)
		i, ok := cuts[k]
		if !ok {
			i = int32(len(verts))
			cuts[k] = i
			verts = append(verts, bisectSource{u, w, t})
		}
		return i, t
	}
	edges := m.Edges
	if edges == nil {
		edges = m.faceEdges()
	}
	for _, e := range edges {
		if crosses(e[0], e[1]) {
			cutOf(e[0], e[1])
		}
	}
	out := m.shell()
	// item is one corner of a face, or a cut between two, with its vertex in out and its side of the plane.
	type item struct {
		v    int32
		src  bisectSource
		side int8
	}
	var corners []bisectSource
	var faces []int32
	// parts holds the first of each face's parts in out, and last their end.
	parts := make([]int32, m.Faces()+1)
	out.FaceOffsets = []int32{0}
	for f := range m.Faces() {
		parts[f] = int32(len(faces))
		lo, hi := m.Face(f)
		var items []item
		pos, neg := false, false
		for c := lo; c < hi; c++ {
			d := c + 1
			if d == hi {
				d = lo
			}
			u, w := m.CornerVerts[c], m.CornerVerts[d]
			items = append(items, item{index[u], bisectSource{int32(c), int32(c), 0}, side[u]})
			pos, neg = pos || side[u] > 0, neg || side[u] < 0
			if crosses(u, w) {
				i, t := cutOf(u, w)
				items = append(items, item{i, bisectSource{int32(c), int32(d), t}, 0})
			}
		}
		var kept [][]int
		switch {
		case !neg:
			kept = [][]int{make([]int, len(items))}
			for i := range items {
				kept[0][i] = i
			}
		case pos:
			sides := make([]int8, len(items))
			for i, it := range items {
				sides[i] = it.side
			}
			dir := cross3(n, m.faceNormal(f))
			kept = bisectParts(sides, func(i int) float64 { return dot3(dir, bisectPoint(m.Positions, verts[items[i].v], side, dist, snap)) })
		}
		for _, part := range kept {
			for _, i := range part {
				out.CornerVerts = append(out.CornerVerts, items[i].v)
				corners = append(corners, items[i].src)
			}
			out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
			faces = append(faces, int32(f))
		}
	}
	parts[m.Faces()] = int32(len(faces))
	if len(faces) == 0 {
		out.FaceOffsets = nil
	}
	out.SharpFaces, out.MaterialIndex = pick(m.SharpFaces, faces), pick(m.MaterialIndex, faces)
	out.Positions = make([][3]float32, len(verts))
	for i, s := range verts {
		out.Positions[i] = f32(bisectPoint(m.Positions, s, side, dist, snap))
	}
	for _, sk := range m.ShapeKeys {
		k := sk
		k.Positions = make([][3]float32, len(verts))
		for i, s := range verts {
			k.Positions[i] = f32(bisectPoint(sk.Positions, s, side, dist, snap))
		}
		out.ShapeKeys = append(out.ShapeKeys, k)
	}
	if m.Weights != nil {
		out.Weights = make([][]Weight, len(verts))
		for i, s := range verts {
			out.Weights[i] = mixWeights(at32(m.Weights, s.a), at32(m.Weights, s.b), s.t)
		}
	}
	for _, uv := range m.UVs {
		data := make([][2]float32, len(corners))
		for i, s := range corners {
			p, q := uv.Data[s.a], uv.Data[s.b]
			for j := range 2 {
				data[i][j] = float32(float64(p[j]) + (float64(q[j])-float64(p[j]))*s.t)
			}
		}
		out.UVs = append(out.UVs, UVMap{Name: uv.Name, Data: data})
	}
	for _, col := range m.Colors {
		src := verts
		if col.Corner {
			src = corners
		}
		data := make([][4]float32, len(src))
		for i, s := range src {
			data[i] = mixColor(col.Data[s.a], col.Data[s.b], s.t, byteColours[col.Name])
		}
		out.Colors = append(out.Colors, ColorAttribute{Name: col.Name, Corner: col.Corner, Data: data})
	}
	floats := func(src []float32) []float32 {
		if src == nil {
			return nil
		}
		dst := make([]float32, len(verts))
		for i, s := range verts {
			p, q := float64(src[s.a]), float64(src[s.b])
			dst[i] = float32(p + (q-p)*s.t)
		}
		return dst
	}
	out.VertexCrease, out.VertexBevelWeight = floats(m.VertexCrease), floats(m.VertexBevelWeight)
	if m.Edges == nil {
		return out
	}
	seen := map[[2]int32]bool{}
	// from is the edge of m each edge of out is or is part of, -1 for one along the plane.
	var from []int32
	add := func(u, w, e int32) {
		if k := edgeKey(u, w); !seen[k] {
			seen[k] = true
			out.Edges = append(out.Edges, [2]int32{u, w})
			from = append(from, e)
		}
	}
	type half struct{ u, w, e int32 }
	var halves []half
	for e, ev := range m.Edges {
		u, w := ev[0], ev[1]
		switch {
		case side[u] >= 0 && side[w] >= 0:
			add(index[u], index[w], int32(e))
		case crosses(u, w):
			i, _ := cutOf(u, w)
			if side[w] > 0 {
				add(i, index[w], int32(e))
			} else {
				halves = append(halves, half{index[u], i, int32(e)})
			}
		}
	}
	for _, h := range halves {
		add(h.u, h.w, h.e)
	}
	// The faces in the order their parts' sides on the plane are added: each edge that crosses the plane or has a vertex on it reaches the faces it is a side of, from the last, and the faces are taken in the reverse of the order they are first reached.
	edgeFaces := map[[2]int32][]int32{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			d := c + 1
			if d == hi {
				d = lo
			}
			k := edgeKey(m.CornerVerts[c], m.CornerVerts[d])
			edgeFaces[k] = append(edgeFaces[k], int32(f))
		}
	}
	var order []int32
	reached := make([]bool, m.Faces())
	for _, e := range m.Edges {
		if !crosses(e[0], e[1]) && side[e[0]] != 0 && side[e[1]] != 0 {
			continue
		}
		fs := edgeFaces[edgeKey(e[0], e[1])]
		for i := len(fs) - 1; i >= 0; i-- {
			if f := fs[i]; !reached[f] {
				reached[f] = true
				order = append(order, f)
			}
		}
	}
	slices.Reverse(order)
	closeFaces := func(from, to int32) {
		for f := from; f < to; f++ {
			lo, hi := out.Face(int(f))
			for c := lo; c < hi; c++ {
				d := c + 1
				if d == hi {
					d = lo
				}
				add(out.CornerVerts[c], out.CornerVerts[d], -1)
			}
		}
	}
	for _, f := range order {
		closeFaces(parts[f], parts[f+1])
	}
	// Any other side a face has that the edges lack.
	closeFaces(0, int32(len(faces)))
	out.SharpEdges, out.Seams = pick(m.SharpEdges, from), pick(m.Seams, from)
	out.EdgeCrease, out.EdgeBevelWeight = pick(m.EdgeCrease, from), pick(m.EdgeBevelWeight, from)
	return out
}

// bisectParts returns the parts a face keeps when bisected, given each of its items' (corners' and cuts') side of the plane, -1 for the side that goes, and their positions along the plane, each part as the items it runs through: the runs of items between ones that go that hold one off the plane, those whose ends are paired in their order along the plane joined into one.
func bisectParts(sides []int8, along func(i int) float64) [][]int {
	n := len(sides)
	i0 := slices.Index(sides, -1)
	var runs [][]int
	var run []int
	kept := false
	for k := 1; k <= n; k++ {
		i := (i0 + k) % n
		if sides[i] >= 0 {
			run = append(run, i)
			kept = kept || sides[i] > 0
			continue
		}
		if kept {
			runs = append(runs, run)
		}
		run, kept = nil, false
	}
	parts := runs
	if len(runs) > 1 {
		type end struct {
			run   int
			start bool
			at    float64
		}
		var ends []end
		for r, run := range runs {
			ends = append(ends, end{r, true, along(run[0])}, end{r, false, along(run[len(run)-1])})
		}
		slices.SortStableFunc(ends, func(p, q end) int { return cmp.Compare(p.at, q.at) })
		// next is the run each run's end is joined to the start of.
		next := make([]int, len(runs))
		ok := true
		for k := 0; k+1 < len(ends); k += 2 {
			p, q := ends[k], ends[k+1]
			if p.start == q.start {
				ok = false
				break
			}
			if p.start {
				p, q = q, p
			}
			next[p.run] = q.run
		}
		if ok {
			parts = nil
			seen := make([]bool, len(runs))
			for r := range runs {
				var part []int
				for x := r; !seen[x]; x = next[x] {
					seen[x] = true
					part = append(part, runs[x]...)
				}
				if part != nil {
					parts = append(parts, part)
				}
			}
		}
	}
	for p, part := range parts {
		k := slices.Index(part, slices.Min(part))
		parts[p] = append(part[k:len(part):len(part)], part[:k]...)
	}
	slices.SortFunc(parts, func(p, q []int) int { return p[0] - q[0] })
	return parts
}

// bisectPoint is the position bisect gives a vertex of source s from positions ps: a kept vertex's own, moved onto the plane by snap times its distance dist from it when its side is 0, and a cut's mixed along its edge.
func bisectPoint(ps [][3]float32, s bisectSource, side []int8, dist []float64, snap [3]float64) [3]float64 {
	p := [3]float64{float64(ps[s.a][0]), float64(ps[s.a][1]), float64(ps[s.a][2])}
	if s.a == s.b {
		if side[s.a] == 0 {
			for j := range 3 {
				p[j] -= dist[s.a] * snap[j]
			}
		}
		return p
	}
	for j := range 3 {
		p[j] += (float64(ps[s.b][j]) - p[j]) * s.t
	}
	return p
}

func f32(p [3]float64) [3]float32 { return [3]float32{float32(p[0]), float32(p[1]), float32(p[2])} }

func at32[T any](s []T, i int32) T {
	var zero T
	if int(i) < len(s) {
		return s[i]
	}
	return zero
}

// mixWeights mixes two vertices' weights t of the way from a to b, a group only one of them is in weighing 0 in the other.
func mixWeights(a, b []Weight, t float64) []Weight {
	if t == 0 {
		return slices.Clone(a)
	}
	var out []Weight
	weight := func(ws []Weight, g int) float64 {
		for _, w := range ws {
			if w.Group == g {
				return float64(w.Weight)
			}
		}
		return 0
	}
	for _, ws := range [][]Weight{a, b} {
		for _, w := range ws {
			if !slices.ContainsFunc(out, func(x Weight) bool { return x.Group == w.Group }) {
				wa, wb := weight(a, w.Group), weight(b, w.Group)
				out = append(out, Weight{Group: w.Group, Weight: float32(wa + (wb-wa)*t)})
			}
		}
	}
	return out
}

// mixColor mixes two linear colours t of the way from a to b; a byte colour mixes in its sRGB bytes and is rounded back to them.
func mixColor(a, b [4]float32, t float64, bytes bool) [4]float32 {
	if t == 0 {
		return a
	}
	var out [4]float32
	for j := range 4 {
		p, q := float64(a[j]), float64(b[j])
		if !bytes {
			out[j] = float32(p + (q-p)*t)
			continue
		}
		if j < 3 {
			p, q = srgbEncode(p), srgbEncode(q)
		}
		x := math.Round((p + (q-p)*t) * 255)
		out[j] = float32(x / 255)
		if j < 3 {
			out[j] = srgbToLinear(byte(x))
		}
	}
	return out
}

// srgbEncode is the sRGB transfer function of a linear value in [0, 1].
func srgbEncode(v float64) float64 {
	v = max(0, min(1, v))
	if v < 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// faceEdges lists the edges of m's faces in the order they first appear.
func (m *Mesh) faceEdges() [][2]int32 {
	var out [][2]int32
	seen := map[[2]int32]bool{}
	for f := range m.Faces() {
		lo, hi := m.Face(f)
		for c := lo; c < hi; c++ {
			d := c + 1
			if d == hi {
				d = lo
			}
			if k := edgeKey(m.CornerVerts[c], m.CornerVerts[d]); !seen[k] {
				seen[k] = true
				out = append(out, [2]int32{m.CornerVerts[c], m.CornerVerts[d]})
			}
		}
	}
	return out
}

// arrayModifier repeats the mesh, each copy moved from the one before by the same offset: the offset object's transform relative to the object, then moved by the mesh's size times the relative offset and by the constant offset. Fit Length takes as many copies as span the length, one more than whole offsets fit in it; Fit Curve does so for the length of the curve object's path (arrayCurveLength).
//
// The start cap's mesh goes one offset before the first copy and the end cap's one after the last, after the copies, start first (arrayCap). When merging, each vertex of a copy goes into the nearest vertex of the copy before within the merge distance, each vertex of the start cap into the first copy's and of the end cap into the last's; with First Last as well each vertex of the first copy goes into the last's. The vertex merged into keeps its own values, as Blender's evaluated meshes show it: its index too, so the first copy's vertices that First Last merges are the ones that go. First Last without Merge merges nothing.
func arrayModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if m.hasCustomNormals() {
		return nil, errCustomNormals
	}
	kind := v.Int("offset_type")
	var shift [3]float64
	if kind&arrayRelative != 0 && len(m.Positions) > 0 {
		lo, hi := m.Positions[0], m.Positions[0]
		for _, p := range m.Positions {
			for i := range 3 {
				lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
			}
		}
		rel := v.Floats("scale")
		for i := range 3 {
			shift[i] += at(rel, i) * float64(hi[i]-lo[i])
		}
	}
	if kind&arrayConstant != 0 {
		c := v.Floats("offset")
		for i := range 3 {
			shift[i] += at(c, i)
		}
	}
	step := Identity()
	if kind&arrayObject != 0 {
		if ob := md.Objects["offset_ob"]; ob != nil {
			inv, ok := o.World.Inverse()
			if !ok {
				return nil, errors.New("the object's transform cannot be inverted")
			}
			step = inv.Mul(ob.World)
		}
	}
	step[12] += shift[0]
	step[13] += shift[1]
	step[14] += shift[2]
	count := int(v.Int("count"))
	// fit returns the number of copies that span length.
	fit := func(length float64) int {
		d := math.Hypot(math.Hypot(step[12], step[13]), step[14])
		if d > 1e-6 {
			return int(math.Floor(length/d+1e-6)) + 1
		}
		return 1
	}
	switch v.Int("fit_type") {
	case arrayFitCount:
	case arrayFitLength:
		count = fit(v.Float("length"))
	case arrayFitCurve:
		length, err := arrayCurveLength(md.Objects["curve_ob"], md.Points)
		if err != nil {
			return nil, err
		}
		count = fit(length)
	default:
		return nil, fmt.Errorf("fit type %d is not evaluated", v.Int("fit_type"))
	}
	if count < 1 {
		count = 1
	}
	startCap, startGroups := arrayCap(md, "start_cap")
	endCap, endGroups := arrayCap(md, "end_cap")
	if count == 1 && startCap == nil && endCap == nil {
		return m, nil
	}
	if count > 100000 || count*len(m.Positions) > 50_000_000 {
		return nil, fmt.Errorf("%d copies of %d vertices are too many to evaluate", count, len(m.Positions))
	}
	uvStep := v.Floats("uv_offset")
	copies := make([]meshCopy, count)
	xf := Identity()
	for k := range copies {
		du, dv := float32(float64(k)*at(uvStep, 0)), float32(float64(k)*at(uvStep, 1))
		copies[k] = meshCopy{xf: xf, flip: xf.Det3() < 0, uv: func(x [2]float32) [2]float32 { return [2]float32{x[0] + du, x[1] + dv} }}
		xf = step.Mul(xf)
	}
	out := m.join(copies)
	n := count * len(m.Positions)
	starts := [2]int{n, n}
	groups := groupNames(o, m)
	if startCap != nil {
		back, ok := step.Inverse()
		if !ok {
			return nil, errors.New("the offset cannot be inverted to place the start cap")
		}
		out = out.withCap(startCap, back, groups, startGroups)
		starts[1] = len(out.Positions)
	}
	if endCap != nil {
		// xf is now the offset taken count times.
		out = out.withCap(endCap, xf, groups, endGroups)
	}
	if v.Int("flags")&arrayMerge == 0 {
		return out, nil
	}
	dist := v.Float("merge_dist")
	nv := len(m.Positions)
	sets := newMergeSets(len(out.Positions))
	// merge sends each vertex in [from, to) into the nearest vertex in [first, last) within the merge distance.
	merge := func(first, last, from, to int) {
		g := newPointGrid(out.Positions, dist)
		for i := first; i < last; i++ {
			g.add(int32(i))
		}
		for i := from; i < to; i++ {
			if j := g.nearest(out.Positions[i], dist); j >= 0 {
				sets.into(int32(i), j)
			}
		}
	}
	for k := 1; k < count; k++ {
		merge((k-1)*nv, k*nv, k*nv, (k+1)*nv)
	}
	if v.Int("flags")&arrayMergeCap != 0 && count > 1 {
		merge(n-nv, n, 0, nv)
	}
	if startCap != nil {
		merge(0, nv, starts[0], starts[1])
	}
	if endCap != nil {
		merge(n-nv, n, starts[1], len(out.Positions))
	}
	return out.weld(sets.roots(), true), nil
}

// MaxElements is the most points, faces or other elements kiln makes with one geometry node whose settings give their number: those of a grid of 1448 by 1448 points, whose GLB is some 80 MB. MaxGrown is the most a curve's resolutions or a modifier or node that subdivides, bevels or sweeps the mesh it is given makes: those of a mesh of a million faces subdivided once, or of 65536 subdivided three times.
const (
	MaxElements = 1 << 21
	MaxGrown    = 1 << 22
)

// CheckSize returns an error when what, made of the product of counts elements, is more than MaxElements.
func CheckSize(what string, counts ...int) error { return checkSize(MaxElements, what, counts) }

// CheckGrown is CheckSize for a mesh or curve that grows by its settings, whose limit is MaxGrown.
func CheckGrown(what string, counts ...int) error { return checkSize(MaxGrown, what, counts) }

func checkSize(limit int, what string, counts []int) error {
	n := 1.0
	for _, c := range counts {
		n *= float64(max(c, 0))
	}
	if n > float64(limit) {
		return fmt.Errorf("it makes %.0f %s, and kiln makes at most %d", n, what, limit)
	}
	return nil
}

// arrayCap returns the mesh of the Array modifier's cap object named by field, as the object's modifiers make it, as Blender evaluates the cap object before the array, and the names of the vertex groups its weights index; nil for no cap or one that is not a mesh object. Blender places the mesh by the copies' offsets alone, whatever the cap object's own transform.
func arrayCap(md Modifier, field string) (*Mesh, []string) {
	c := md.Objects[field]
	if c == nil || c.Type != "mesh" {
		return nil, nil
	}
	var cm *Mesh
	if md.Evaluate != nil {
		cm = md.Evaluate(c)
	}
	if cm == nil {
		cm = c.Mesh
	}
	if cm == nil {
		return nil, nil
	}
	return cm, groupNames(c, cm)
}

// withCap returns m with cap's mesh c after it, moved by xf, as the Array modifier adds a cap, its faces never turned over, as Blender's evaluated meshes show it: the result keeps only m's layers, c's faces taking their own material indices, its corners their UVs from c's UV map of the same name, its vertices their weights in c's vertex groups (named by cGroups) of the same names as m's (named by groups) and its edges, vertices and faces their sharp marks, seams, creases and bevel weights, each zero where c lacks it, and its vertices and corners white for a colour attribute c lacks on that domain. c's vertices keep their place in each of m's shape keys.
func (m *Mesh) withCap(c *Mesh, xf Mat4, groups, cGroups []string) *Mesh {
	out := m.shell()
	nv, nf, nc := len(m.Positions), m.Faces(), len(m.CornerVerts)
	cv, cf, cc := len(c.Positions), c.Faces(), len(c.CornerVerts)
	out.Positions = slices.Clone(m.Positions)
	for _, p := range c.Positions {
		out.Positions = append(out.Positions, xfPoint(xf, p))
	}
	out.FaceOffsets = slices.Clone(m.FaceOffsets[:nf])
	for f := range cf {
		a, _ := c.Face(f)
		out.FaceOffsets = append(out.FaceOffsets, int32(nc+a))
	}
	if nf+cf > 0 {
		out.FaceOffsets = append(out.FaceOffsets, int32(nc+cc))
	}
	out.CornerVerts = slices.Clone(m.CornerVerts)
	for _, x := range c.CornerVerts {
		out.CornerVerts = append(out.CornerVerts, x+int32(nv))
	}
	// Without the cap's edges the result has none, and they are derived from its faces.
	if m.Edges != nil && c.Edges != nil {
		out.Edges = slices.Clone(m.Edges)
		for _, e := range c.Edges {
			out.Edges = append(out.Edges, [2]int32{e[0] + int32(nv), e[1] + int32(nv)})
		}
		out.SharpEdges, out.Seams = capSlices(m.SharpEdges, len(m.Edges), c.SharpEdges, len(c.Edges)), capSlices(m.Seams, len(m.Edges), c.Seams, len(c.Edges))
		out.EdgeCrease, out.EdgeBevelWeight = capSlices(m.EdgeCrease, len(m.Edges), c.EdgeCrease, len(c.Edges)), capSlices(m.EdgeBevelWeight, len(m.Edges), c.EdgeBevelWeight, len(c.Edges))
	}
	out.VertexCrease, out.VertexBevelWeight = capSlices(m.VertexCrease, nv, c.VertexCrease, cv), capSlices(m.VertexBevelWeight, nv, c.VertexBevelWeight, cv)
	if m.SharpFaces != nil {
		out.SharpFaces = joinSlices(m.SharpFaces, nf, c.SharpFaces, cf)
	}
	out.MaterialIndex = joinSlices(m.MaterialIndex, nf, c.MaterialIndex, cf)
	out.UVs = make([]UVMap, len(m.UVs))
	for i, uv := range m.UVs {
		out.UVs[i] = UVMap{Name: uv.Name, Data: slices.Clone(uv.Data)}
		if j := slices.IndexFunc(c.UVs, func(x UVMap) bool { return x.Name == uv.Name }); j >= 0 {
			out.UVs[i].Data = append(out.UVs[i].Data, c.UVs[j].Data...)
		} else {
			out.UVs[i].Data = append(out.UVs[i].Data, make([][2]float32, cc)...)
		}
	}
	out.Colors = make([]ColorAttribute, len(m.Colors))
	for i, col := range m.Colors {
		out.Colors[i] = ColorAttribute{Name: col.Name, Corner: col.Corner, Data: slices.Clone(col.Data)}
		if j := slices.IndexFunc(c.Colors, func(x ColorAttribute) bool { return x.Name == col.Name && x.Corner == col.Corner }); j >= 0 {
			out.Colors[i].Data = append(out.Colors[i].Data, c.Colors[j].Data...)
			continue
		}
		k := cv
		if col.Corner {
			k = cc
		}
		for range k {
			out.Colors[i].Data = append(out.Colors[i].Data, [4]float32{1, 1, 1, 1})
		}
	}
	out.ShapeKeys = make([]ShapeKey, len(m.ShapeKeys))
	for i, sk := range m.ShapeKeys {
		out.ShapeKeys[i] = sk
		out.ShapeKeys[i].Positions = slices.Clone(sk.Positions)
		out.ShapeKeys[i].Positions = append(out.ShapeKeys[i].Positions, out.Positions[nv:]...)
	}
	// The cap's weights in the groups m has by name, and in the SkinGroups.
	if len(m.VertexGroups) > 0 {
		groups = m.VertexGroups
	}
	to := make([]int, len(cGroups))
	for i, g := range cGroups {
		if to[i] = slices.Index(groups, g); to[i] < 0 && strings.HasPrefix(g, SkinGroup) {
			to[i] = len(groups)
			groups = append(slices.Clip(groups), g)
			out.VertexGroups = groups
		}
	}
	var capWeights [][]Weight
	for v := range cv {
		var ws []Weight
		if v < len(c.Weights) {
			for _, w := range c.Weights[v] {
				if w.Group >= 0 && w.Group < len(to) && to[w.Group] >= 0 {
					ws = append(ws, Weight{Group: to[w.Group], Weight: w.Weight})
				}
			}
		}
		if ws != nil && capWeights == nil {
			capWeights = make([][]Weight, cv)
		}
		if capWeights != nil {
			capWeights[v] = ws
		}
	}
	if m.Weights != nil || capWeights != nil {
		out.Weights = joinSlices(m.Weights, nv, capWeights, cv)
	}
	return out
}

// capSlices is joinSlices of a layer of a mesh with n elements and its cap's with m, nil where the mesh lacks the layer.
func capSlices[T any](a []T, n int, b []T, m int) []T {
	if a == nil {
		return nil
	}
	return joinSlices(a, n, b, m)
}

// arrayCurveLength is the length Fit Curve spans, as Blender's evaluated meshes show it: the length of the path of the curve object's first spline (Paths), its points joined by straight lines and closed round a cyclic spline, a 2D curve's as a 3D one's, its control points where its modifiers move them when eval is set, times the curve object's scale, the length its world transform gives the vector (1, 1, 1) over √3 (so 2 for a uniform scale of 2, whatever the rotation), whatever the array object's own transform; 0 for no curve. Blender does not make the modifier wait for the curve object's transform, so the first evaluation of a file it has just opened may, with several threads, take the curve as unscaled; kiln follows every later evaluation.
func arrayCurveLength(c *Object, eval PointEval) (float64, error) {
	if c == nil {
		return 0, nil
	}
	cu := c.Curve()
	if eval != nil {
		var err error
		if cu, err = c.DeformedCurve(eval); err != nil {
			return 0, err
		}
	}
	if cu == nil {
		return 0, nil
	}
	cu.ThreeD = true
	paths := cu.Paths()
	if len(paths) == 0 {
		return 0, nil
	}
	pts := paths[0].Points
	length := 0.0
	for i := 1; i < len(pts); i++ {
		length += len3(sub3(pts[i].Pos, pts[i-1].Pos))
	}
	if paths[0].Cyclic && len(pts) > 1 {
		length += len3(sub3(pts[0].Pos, pts[len(pts)-1].Pos))
	}
	return length * len3(c.World.Vector([3]float64{1, 1, 1})) / math.Sqrt(3), nil
}

// weldModifier merges vertices within the merge distance of each other, at their mean: in All mode any such vertices, each vertex in turn taking those near it not yet taken; in Connected mode only the ends of edges that short (of edges without faces when only loose edges are asked for). A vertex group limits it to the vertices in the group, or out of it when inverted.
func weldModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if m.hasCustomNormals() {
		return nil, errCustomNormals
	}
	dist := v.Float("merge_dist")
	flag := v.Int("flag")
	use := make([]bool, len(m.Positions))
	for i := range use {
		use[i] = true
	}
	if name := v.String("defgrp_name"); name != "" {
		if w, ok := groupWeights(o, m, name); ok {
			for i := range use {
				use[i] = (w[i] > 0) != (flag&weldInvertGroup != 0)
			}
		}
	}
	sets := newMergeSets(len(m.Positions))
	if v.Int("mode") == weldConnected {
		edges := m.Edges
		if flag&weldLooseEdges != 0 {
			inFace := map[[2]int32]bool{}
			t := m.corners()
			for k := range t.edges {
				inFace[k] = true
			}
			edges = nil
			for _, e := range m.Edges {
				if !inFace[edgeKey(e[0], e[1])] {
					edges = append(edges, e)
				}
			}
		} else if edges == nil {
			for k := range m.corners().edges {
				edges = append(edges, k)
			}
		}
		for _, e := range edges {
			if use[e[0]] && use[e[1]] && dist3(m.Positions[e[0]], m.Positions[e[1]]) <= dist {
				sets.union(e[0], e[1])
			}
		}
	} else {
		g := newPointGrid(m.Positions, dist)
		for i := range m.Positions {
			if use[i] {
				g.add(int32(i))
			}
		}
		taken := make([]bool, len(m.Positions))
		for i := range m.Positions {
			if !use[i] || taken[i] {
				continue
			}
			taken[i] = true
			g.near(m.Positions[i], dist, func(j int32, _ float64) {
				if !taken[j] {
					taken[j] = true
					sets.union(int32(i), j)
				}
			})
		}
	}
	return m.weld(sets.roots(), false), nil
}

// edgeSplitModifier splits the mesh along the edges whose faces meet at more than the split angle and the edges marked sharp, as asked: the faces on either side of such an edge stop sharing its vertices.
func edgeSplitModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if m.hasCustomNormals() {
		return nil, errCustomNormals
	}
	flags := v.Int("flags")
	angle := v.Float("split_angle")
	t := m.corners()
	fn := m.faceNormals()
	marked := map[[2]int32]bool{}
	if flags&splitBySharp != 0 && m.SharpEdges != nil {
		for e, s := range m.SharpEdges {
			if s && e < len(m.Edges) {
				marked[edgeKey(m.Edges[e][0], m.Edges[e][1])] = true
			}
		}
	}
	sets := newMergeSets(len(m.CornerVerts))
	for k, uses := range t.edges {
		if len(uses) != 2 {
			continue
		}
		c1, c2 := uses[0], uses[1]
		if m.CornerVerts[c1] != m.CornerVerts[t.next[c2]] {
			continue
		}
		if marked[k] || (flags&splitByAngle != 0 && angle3(fn[t.face[c1]], fn[t.face[c2]]) > angle) {
			continue
		}
		sets.union(c1, t.next[c2])
		sets.union(t.next[c1], c2)
	}
	// Each group of corners at a vertex keeps a vertex of its own: the vertex itself for the first group, a copy for each other.
	corner := make([]int32, len(m.CornerVerts))
	source := make([]int32, len(m.Positions))
	for i := range source {
		source[i] = int32(i)
	}
	owner := make([]int32, len(m.Positions))
	for i := range owner {
		owner[i] = -1
	}
	group := map[int32]int32{}
	for c, vert := range m.CornerVerts {
		r := sets.find(int32(c))
		if nv, ok := group[r]; ok {
			corner[c] = nv
			continue
		}
		nv := vert
		if owner[vert] >= 0 {
			nv = int32(len(source))
			source = append(source, vert)
		} else {
			owner[vert] = r
		}
		group[r] = nv
		corner[c] = nv
	}
	if len(source) == len(m.Positions) {
		return m, nil
	}
	return m.splitVertices(corner, source), nil
}

// splitVertices returns m with its corners on new vertices: corner c on vertex corner[c], new vertex i a copy of vertex source[i]. Edges are remade from the faces, each keeping the sharpness of the edge it was cut from, with the loose edges kept.
func (m *Mesh) splitVertices(corner, source []int32) *Mesh {
	out := m.shell()
	out.FaceOffsets, out.SharpFaces, out.MaterialIndex, out.UVs = m.FaceOffsets, m.SharpFaces, m.MaterialIndex, m.UVs
	out.CornerVerts = corner
	out.Positions = make([][3]float32, len(source))
	for i, s := range source {
		out.Positions[i] = m.Positions[s]
	}
	for _, sk := range m.ShapeKeys {
		k := sk
		k.Positions = make([][3]float32, len(source))
		for i, s := range source {
			k.Positions[i] = sk.Positions[s]
		}
		out.ShapeKeys = append(out.ShapeKeys, k)
	}
	if m.Weights != nil {
		out.Weights = make([][]Weight, len(source))
		for i, s := range source {
			out.Weights[i] = m.Weights[s]
		}
	}
	for _, col := range m.Colors {
		if col.Corner {
			out.Colors = append(out.Colors, col)
			continue
		}
		c := ColorAttribute{Name: col.Name, Data: make([][4]float32, len(source))}
		for i, s := range source {
			c.Data[i] = col.Data[s]
		}
		out.Colors = append(out.Colors, c)
	}
	if m.Edges == nil {
		return out
	}
	sharp := map[[2]int32]bool{}
	for e, ev := range m.Edges {
		if m.SharpEdges != nil && m.SharpEdges[e] {
			sharp[edgeKey(ev[0], ev[1])] = true
		}
	}
	inFace := map[[2]int32]bool{}
	seen := map[[2]int32]bool{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			d := c + 1
			if d == b {
				d = a
			}
			inFace[edgeKey(m.CornerVerts[c], m.CornerVerts[d])] = true
			k := edgeKey(corner[c], corner[d])
			if seen[k] {
				continue
			}
			seen[k] = true
			out.Edges = append(out.Edges, k)
			if m.SharpEdges != nil {
				out.SharpEdges = append(out.SharpEdges, sharp[edgeKey(m.CornerVerts[c], m.CornerVerts[d])])
			}
		}
	}
	for e, ev := range m.Edges {
		if !inFace[edgeKey(ev[0], ev[1])] {
			out.Edges = append(out.Edges, ev)
			if m.SharpEdges != nil {
				out.SharpEdges = append(out.SharpEdges, m.SharpEdges[e])
			}
		}
	}
	return out
}

// displaceModifier moves each vertex by the strength times its texture value less the midlevel, times its weight in the vertex group: along the vertex's normal (its custom normal for Custom Normal, when the mesh has custom normals) or along the object's X, Y or Z axis, or the world's as the object's transposed matrix carries it; for RGB to XYZ by each of the colour's channels less the midlevel along the matching axis. The texture is sampled as ModifierTexture does, its intensity the average of a colour's channels; a modifier without a texture reads a full value, white, and its RGB to XYZ leaves the mesh as it is.
func displaceModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	dir := v.Int("direction")
	if dir < 0 || dir > displaceCustomNormal {
		return nil, fmt.Errorf("displacement direction %d is not evaluated", dir)
	}
	tex, err := ModifierTexture(o, m, md, m.Positions)
	if err != nil {
		return nil, err
	}
	if dir == displaceRGB && tex == nil {
		// Without a texture there is no colour to move by, and Blender leaves the mesh where it is.
		return m, nil
	}
	mid, strength := v.Float("midlevel"), v.Float("strength")
	var weights []float64
	if name := v.String("defgrp_name"); name != "" {
		w, ok := groupWeights(o, m, name)
		if ok {
			weights = w
			if v.Int("flag")&displaceInvertGroup != 0 {
				for i := range weights {
					weights[i] = 1 - weights[i]
				}
			}
		}
	}
	global := v.Int("space") == displaceGlobal
	// axisOf is the object-space direction of axis k: the object's own, or the world's, which Blender turns into the object's space by the transpose of the object's rotation and scale; for a scaled object that is not the inverse, and the axis is the matrix's row.
	axisOf := func(k int) [3]float64 {
		if global {
			w := o.World
			return [3]float64{w[k], w[4+k], w[8+k]}
		}
		var a [3]float64
		a[k] = 1
		return a
	}
	var normals [][3]float64
	var axis [3]float64
	switch {
	case dir == displaceRGB:
	case dir == displaceNormal || (dir == displaceCustomNormal && !m.hasCustomNormals()):
		normals = m.vertexNormals()
	case dir == displaceCustomNormal:
		normals = m.customVertexNormals()
	default:
		axis = axisOf(int(dir))
	}
	out := *m
	out.Positions = make([][3]float32, len(m.Positions))
	delta := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		w := strength
		if weights != nil {
			w *= weights[i]
		}
		switch {
		case dir == displaceRGB:
			c := tex[i].RGBA
			for k := range 3 {
				delta[i] = add3(delta[i], scale3(axisOf(k), (float64(c[k])-mid)*w))
			}
		default:
			a := axis
			if normals != nil {
				a = normals[i]
			}
			value := 1.0
			if tex != nil {
				value = float64(tex[i].Intensity)
			}
			delta[i] = scale3(a, (value-mid)*w)
		}
		out.Positions[i] = [3]float32{float32(float64(p[0]) + delta[i][0]), float32(float64(p[1]) + delta[i][1]), float32(float64(p[2]) + delta[i][2])}
	}
	out.ShapeKeys = make([]ShapeKey, len(m.ShapeKeys))
	for k, sk := range m.ShapeKeys {
		out.ShapeKeys[k] = sk
		out.ShapeKeys[k].Positions = make([][3]float32, len(sk.Positions))
		for i, p := range sk.Positions {
			out.ShapeKeys[k].Positions[i] = [3]float32{float32(float64(p[0]) + delta[i][0]), float32(float64(p[1]) + delta[i][1]), float32(float64(p[2]) + delta[i][2])}
		}
	}
	return &out, nil
}

// customVertexNormals returns each vertex's corners' normals averaged, which follow the custom normals.
func (m *Mesh) customVertexNormals() [][3]float64 {
	out := make([][3]float64, len(m.Positions))
	for c, n := range m.CornerNormals(m.version) {
		v := m.CornerVerts[c]
		out[v] = add3(out[v], [3]float64{float64(n[0]), float64(n[1]), float64(n[2])})
	}
	for v := range out {
		out[v] = norm3(out[v])
	}
	return out
}

// FlipSideName returns a name with its side swapped, left for right and right for left, as Blender names the mirror of a bone or vertex group; a name with no side comes back unchanged. A numeric suffix (.001) is kept and not read as part of the name. The side is, first matching: a single L, R, l or r ending the name after a separator (., _, - or space), or starting it before one; else, in a name of six or more characters, the word right, then left, at its start or end, in any case, written back in the case it had (left, Left or LEFT).
func FlipSideName(name string) string {
	if len(name) < 3 {
		return name
	}
	base, number := name, ""
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		if s := name[i+1:]; s != "" && isDigit(s[0]) && isDigit(s[len(s)-1]) {
			base, number = name[:i], name[i:]
		}
	}
	return flipBase(base) + number
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isSeparator(c byte) bool { return c == '.' || c == '_' || c == '-' || c == ' ' }

func flipLetter(c byte) (byte, bool) {
	switch c {
	case 'L':
		return 'R', true
	case 'R':
		return 'L', true
	case 'l':
		return 'r', true
	case 'r':
		return 'l', true
	}
	return c, false
}

func flipBase(s string) string {
	n := len(s)
	if n >= 2 && isSeparator(s[n-2]) {
		if c, ok := flipLetter(s[n-1]); ok {
			return s[:n-1] + string(c)
		}
	}
	if n >= 2 && isSeparator(s[1]) {
		if c, ok := flipLetter(s[0]); ok {
			return string(c) + s[1:]
		}
	}
	if n < 6 {
		return s
	}
	lower := strings.ToLower(s)
	for _, w := range [][2]string{{"right", "left"}, {"left", "right"}} {
		if strings.HasPrefix(lower, w[0]) {
			return sameCase(s[:len(w[0])], w[1]) + s[len(w[0]):]
		}
		if strings.HasSuffix(lower, w[0]) {
			k := n - len(w[0])
			return s[:k] + sameCase(s[k:], w[1])
		}
	}
	return s
}

// sameCase writes word in the case of was: lower case when was starts lower case, capitalised when only its first letter is upper case, else upper case.
func sameCase(was, word string) string {
	switch {
	case was[0] >= 'a' && was[0] <= 'z':
		return word
	case was[1] >= 'a' && was[1] <= 'z':
		return strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.ToUpper(word)
}
