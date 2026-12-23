package blend

// The generate and deform modifiers kiln evaluates itself. This file was written from the Blender manual (Modeling > Modifiers > Generate > Mirror, Array, Weld and Edge Split, and Deform > Displace), from the settings' stored values observed by saving files from Blender's Python API, and from the meshes Blender evaluates for the fixtures, without reference to Blender's source code.
//
// Each evaluator takes the mesh the modifiers before it made and returns a new one, leaving its input as it was, and returns an error for a setting it does not cover so that the importer can report the modifier and go on without it.

import (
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
	mirrorBisect = 256 | 512 | 1024
	mirrorUDIM   = 16384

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

// Copies returns the copies of m moved by each of xfs one after another, as the Array modifier joins its copies (join): copy k's vertex v is vertex k*len(m.Positions)+v, and so on for its edges, faces and corners, with its UVs, colours, weights and shape keys.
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
		if m.SharpEdges != nil {
			out.SharpEdges = append(out.SharpEdges, m.SharpEdges...)
		}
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

// weld merges vertices: each vertex v goes into vertex into[v], which goes into itself. A merged vertex keeps its own position, weights, colours and shape key positions when keep is set, else takes the mean of the vertices merged into it. Faces lose the corners that come to repeat the vertex before them, and a face left with fewer than three corners, or with the same vertices as a face before it, is removed; edges likewise.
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
	if m.Edges != nil {
		at := map[[2]int32]int{}
		for e, ev := range m.Edges {
			a, b := newIndex[ev[0]], newIndex[ev[1]]
			if a == b {
				continue
			}
			sharp := m.SharpEdges != nil && m.SharpEdges[e]
			k := edgeKey(a, b)
			if i, ok := at[k]; ok {
				if sharp {
					out.SharpEdges[i] = true
				}
				continue
			}
			at[k] = len(out.Edges)
			out.Edges = append(out.Edges, [2]int32{a, b})
			if m.SharpEdges != nil {
				out.SharpEdges = append(out.SharpEdges, sharp)
			}
		}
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

func (s mergeSets) roots() []int32 {
	out := make([]int32, len(s))
	for v := range s {
		out[v] = s.find(int32(v))
	}
	return out
}

// mirrorModifier mirrors the mesh across its object's X, Y and Z planes in turn, or those of the mirror object, each time adding a turned-over copy of what is there and merging each vertex with its own mirror image when they are within the merge distance.
func mirrorModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&mirrorBisect != 0 {
		return nil, errors.New("bisect is not evaluated")
	}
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
	if mo := md.Objects["mirror_ob"]; mo != nil {
		inv, ok := o.World.Inverse()
		if !ok {
			return nil, errors.New("the object's transform cannot be inverted")
		}
		back = inv.Mul(mo.World)
		if frame, ok = back.Inverse(); !ok {
			return nil, errors.New("the mirror object's transform cannot be inverted")
		}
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
	tol := v.Float("tolerance")
	out := m
	for a := range 3 {
		if !axes[a] {
			continue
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

// arrayModifier repeats the mesh, each copy moved from the one before by the same offset: the offset object's transform relative to the object, then moved by the mesh's size times the relative offset and by the constant offset. When merging, each vertex of a copy goes into the nearest vertex of the copy before within the merge distance, and with caps each vertex of the last copy into the first's, the earlier vertex keeping its own values.
func arrayModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	if v.Ptr("start_cap") != 0 || v.Ptr("end_cap") != 0 {
		return nil, errors.New("start and end caps are not evaluated")
	}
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
	switch v.Int("fit_type") {
	case arrayFitCount:
	case arrayFitLength:
		d := math.Hypot(math.Hypot(step[12], step[13]), step[14])
		count = 1
		if d > 1e-6 {
			count = int(math.Floor(v.Float("length")/d+1e-6)) + 1
		}
	default:
		return nil, errors.New("fitting to a curve is not evaluated")
	}
	if count < 1 {
		count = 1
	}
	if count == 1 {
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
	flags := v.Int("flags")
	if flags&(arrayMerge|arrayMergeCap) == 0 {
		return out, nil
	}
	dist := v.Float("merge_dist")
	n := len(m.Positions)
	sets := newMergeSets(len(out.Positions))
	// pair merges each vertex of copy b into the nearest vertex of copy a within the merge distance.
	pair := func(a, b int) {
		g := newPointGrid(out.Positions, dist)
		for i := range n {
			g.add(int32(a*n + i))
		}
		for i := range n {
			if j := g.nearest(out.Positions[b*n+i], dist); j >= 0 {
				sets.union(j, int32(b*n+i))
			}
		}
	}
	if flags&arrayMerge != 0 {
		for k := 1; k < count; k++ {
			pair(k-1, k)
		}
	}
	if flags&arrayMergeCap != 0 {
		pair(0, count-1)
	}
	return out.weld(sets.roots(), true), nil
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
