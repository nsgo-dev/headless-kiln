package blend

// The Vertex Weight Edit, Mix and Proximity modifiers and the Mask modifier. This file was written from the Blender manual (Modeling > Modifiers > Edit > Vertex Weight Edit, Mix and Proximity, and Generate > Mask) and from the weights and vertices Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
)

// The weight falloff types the Vertex Weight Edit and Proximity modifiers store.
const (
	weightLinear = 0
	weightCurve  = 1
	weightSharp  = 2
	weightSmooth = 3
	weightRoot   = 4
	weightSphere = 7
	weightRandom = 8
	weightStep   = 9
)

// weightFalloff maps a weight in [0, 1] through a falloff, as the Vertex Weight modifiers do; curve is the custom curve and random the vertex's random number in [0, 1), which the random falloff multiplies the weight by.
func weightFalloff(kind int64, w float64, curve *blendfunc.CurveMapping, random float64) (float64, error) {
	switch kind {
	case weightLinear:
		return w, nil
	case weightCurve:
		if curve == nil {
			return w, nil
		}
		return float64(curve.Evaluate(0, float32(w))), nil
	case weightSharp:
		return w * w, nil
	case weightSmooth:
		return w * w * (3 - 2*w), nil
	case weightRoot:
		return math.Sqrt(w), nil
	case weightSphere:
		return math.Sqrt(max(0, 2*w-w*w)), nil
	case weightStep:
		if w >= 0.5 {
			return 1, nil
		}
		return 0, nil
	case weightRandom:
		return w * random, nil
	}
	return 0, fmt.Errorf("falloff type %d is not evaluated", kind)
}

// vertexRandom returns a random number in [0, 1) for vertex v of the object named name, the same on every evaluation. Blender draws the random falloff's numbers from a generator seeded per object whose sequence is not reproduced here; these are uniform over the same range, so a random falloff keeps its distribution but not Blender's values.
func vertexRandom(name string, v int) float64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	x := h.Sum64() + uint64(v)*0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}

// curveMappingOf reads a CurveMapping's first curve.
func curveMappingOf(v Value) *blendfunc.CurveMapping {
	if !v.Valid() {
		return nil
	}
	m := &blendfunc.CurveMapping{Extrapolate: v.Int("flag")&blendfunc.CurveMappingExtrapolate != 0, Clip: v.Int("flag")&blendfunc.CurveMappingClip != 0}
	clip := v.Sub("clipr")
	m.ClipMin = [2]float32{float32(clip.Float("xmin")), float32(clip.Float("ymin"))}
	m.ClipMax = [2]float32{float32(clip.Float("xmax")), float32(clip.Float("ymax"))}
	var c blendfunc.CurveMap
	if cm := v.Index(0, "cm"); cm.Valid() {
		pts := cm.Elems("curve")
		pts = pts[:min(len(pts), max(0, int(cm.Int("totpoint"))))]
		for _, p := range pts {
			// The flag's bits 2 and 4 are the point's handle type.
			c.Points = append(c.Points, blendfunc.CurvePoint{X: float32(p.Float("x")), Y: float32(p.Float("y")), Handle: blendfunc.CurveHandle(p.Int("flag") & 6)})
		}
	}
	if len(c.Points) == 0 {
		c.Points = []blendfunc.CurvePoint{{X: 0, Y: 0}, {X: 1, Y: 1}}
	}
	m.Curves = []blendfunc.CurveMap{c}
	m.Init()
	return m
}

// weightTable is a mesh's vertex weights being changed: a copy of each vertex's weights.
type weightTable [][]Weight

func (m *Mesh) weightTable() weightTable {
	t := make(weightTable, len(m.Positions))
	for v := range t {
		if v < len(m.Weights) {
			t[v] = slices.Clone(m.Weights[v])
		}
	}
	return t
}

// get returns vertex v's weight in group g and whether it is in it.
func (t weightTable) get(v, g int) (float64, bool) {
	for _, w := range t[v] {
		if w.Group == g {
			return float64(w.Weight), true
		}
	}
	return 0, false
}

// set puts vertex v in group g with weight w, clamped to [0, 1].
func (t weightTable) set(v, g int, w float64) {
	w = max(0, min(1, w))
	for i := range t[v] {
		if t[v][i].Group == g {
			t[v][i].Weight = float32(w)
			return
		}
	}
	t[v] = append(t[v], Weight{Group: g, Weight: float32(w)})
}

func (t weightTable) remove(v, g int) {
	t[v] = slices.DeleteFunc(t[v], func(w Weight) bool { return w.Group == g })
}

// withWeights returns m with the weights of t.
func (m *Mesh) withWeights(t weightTable) *Mesh {
	out := *m
	out.Weights = t
	return &out
}

// weightMask returns each vertex's influence: the constant times its value of the mask texture when there is one, otherwise times its weight in the mask group (inverted or not), or the constant alone without either. The group is ignored when there is a texture.
func weightMask(o *Object, m *Mesh, md Modifier, invert bool) ([]float64, error) {
	v := md.Value
	c := v.Float("mask_constant")
	out := make([]float64, len(m.Positions))
	if v.Ptr("mask_texture") != 0 {
		tex, err := textureInfluence(o, m, md)
		if err != nil {
			return nil, err
		}
		for i, x := range tex {
			out[i] = c * x
		}
		return out, nil
	}
	w, _, ok := groupMembers(o, m, v.String("mask_defgrp_name"))
	for i := range out {
		out[i] = c
		if ok {
			x := w[i]
			if invert {
				x = 1 - x
			}
			out[i] *= x
		}
	}
	return out, nil
}

// normalizeRange maps the values at the marked indices onto [0, 1] by their least and greatest.
func normalizeRange(ws []float64, use []bool) {
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, w := range ws {
		if use[i] {
			lo, hi = min(lo, w), max(hi, w)
		}
	}
	if hi <= lo {
		return
	}
	for i := range ws {
		if use[i] {
			ws[i] = (ws[i] - lo) / (hi - lo)
		}
	}
}

// The Vertex Weight Edit modifier's stored flags.
const (
	weightEditNormalize  = 1
	weightEditInvert     = 2
	weightEditInvertMask = 4
	weightEditAdd        = 8
	weightEditRemove     = 16
)

// weightEditModifier maps each vertex's weight in the group, the default weight for a vertex outside it, through the falloff (inverted: one less it), mixes the vertex's weight towards that by its influence, then with Normalize maps the results onto [0, 1] by the least and greatest of every vertex's. A vertex in the group is removed from it below the remove threshold when Group Remove is on; one outside is added above the add threshold when Group Add is on.
func weightEditModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	g := slices.Index(groupNames(o, m), v.String("defgrp_name"))
	if g < 0 {
		return m, nil
	}
	flags := v.Int("edit_flags")
	mask, err := weightMask(o, m, md, flags&weightEditInvertMask != 0)
	if err != nil {
		return nil, err
	}
	curve := curveMappingOf(v.Get("cmap_curve"))
	t := m.weightTable()
	def := v.Float("default_weight")
	org := make([]float64, len(m.Positions))
	in := make([]bool, len(m.Positions))
	nw := make([]float64, len(m.Positions))
	all := make([]bool, len(m.Positions))
	for i := range org {
		org[i], in[i] = t.get(i, g)
		if !in[i] {
			org[i] = def
		}
		f, err := weightFalloff(v.Int("falloff_type"), max(0, min(1, org[i])), curve, vertexRandom(o.Name, i))
		if err != nil {
			return nil, err
		}
		if flags&weightEditInvert != 0 {
			f = 1 - f
		}
		nw[i], all[i] = org[i]+(f-org[i])*mask[i], true
	}
	if flags&weightEditNormalize != 0 {
		normalizeRange(nw, all)
	}
	add, rem := v.Float("add_threshold"), v.Float("rem_threshold")
	for i := range org {
		w := max(0, min(1, nw[i]))
		switch {
		case in[i] && flags&weightEditRemove != 0 && w < rem:
			t.remove(i, g)
		case in[i]:
			t.set(i, g, w)
		case flags&weightEditAdd != 0 && w > add:
			t.set(i, g, w)
		}
	}
	return m.withWeights(t), nil
}

// The Vertex Weight Mix modifier's stored settings.
const (
	mixSet = 1
	mixAdd = 2
	mixSub = 3
	mixMul = 4
	mixDiv = 5
	mixDif = 6
	mixAvg = 7
	mixMin = 8
	mixMax = 9

	mixAll = 1
	mixA   = 2
	mixB   = 3
	mixOr  = 4
	mixAnd = 5

	mixInvertMask = 1
	mixNormalize  = 2
	mixInvertA    = 4
	mixInvertB    = 8
)

// weightMixModifier combines each chosen vertex's weights in groups A and B (the default weight for a group it is not in, either one less itself when inverted) by the mix mode, mixes the vertex's A weight (inverted or not) towards that by its influence, with Normalize maps the results onto [0, 1] by their least and greatest, and writes them, clamped to [0, 1], to group A. The vertices are all, those in A, in B, in either or in both.
func weightMixModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	names := groupNames(o, m)
	ga, gb := slices.Index(names, v.String("defgrp_name_a")), slices.Index(names, v.String("defgrp_name_b"))
	if ga < 0 {
		return m, nil
	}
	flag, mode, set := v.Int("flag"), v.Int("mix_mode"), v.Int("mix_set")
	if mode < mixSet || mode > mixMax {
		return nil, fmt.Errorf("mix mode %d is not evaluated", mode)
	}
	if set < mixAll || set > mixAnd {
		return nil, fmt.Errorf("vertex set %d is not evaluated", set)
	}
	mask, err := weightMask(o, m, md, flag&mixInvertMask != 0)
	if err != nil {
		return nil, err
	}
	t := m.weightTable()
	da, db := v.Float("default_weight_a"), v.Float("default_weight_b")
	a := make([]float64, len(m.Positions))
	res := make([]float64, len(m.Positions))
	use := make([]bool, len(m.Positions))
	for i := range a {
		wa, inA := t.get(i, ga)
		var wb float64
		inB := false
		if gb >= 0 {
			wb, inB = t.get(i, gb)
		}
		switch set {
		case mixAll:
			use[i] = true
		case mixA:
			use[i] = inA
		case mixB:
			use[i] = inB
		case mixOr:
			use[i] = inA || inB
		case mixAnd:
			use[i] = inA && inB
		}
		if !inA {
			wa = da
		}
		if !inB {
			wb = db
		}
		if flag&mixInvertA != 0 {
			wa = 1 - wa
		}
		if flag&mixInvertB != 0 {
			wb = 1 - wb
		}
		a[i] = wa
		switch mode {
		case mixSet:
			res[i] = wb
		case mixAdd:
			res[i] = wa + wb
		case mixSub:
			res[i] = wa - wb
		case mixMul:
			res[i] = wa * wb
		case mixDiv:
			if wb == 0 {
				res[i] = math.Copysign(math.Inf(1), wa)
				if wa == 0 {
					res[i] = 0
				}
			} else {
				res[i] = wa / wb
			}
		case mixDif:
			res[i] = math.Abs(wa - wb)
		case mixAvg:
			res[i] = (wa + wb) / 2
		case mixMin:
			res[i] = min(wa, wb)
		case mixMax:
			res[i] = max(wa, wb)
		}
	}
	for i := range res {
		res[i] = a[i] + (res[i]-a[i])*mask[i]
	}
	if flag&mixNormalize != 0 {
		normalizeRange(res, use)
	}
	for i := range a {
		if use[i] {
			t.set(i, ga, res[i])
		}
	}
	return m.withWeights(t), nil
}

// The Vertex Weight Proximity modifier's stored settings.
const (
	proximityObject   = 1
	proximityGeometry = 2

	proximityVerts      = 1
	proximityEdges      = 2
	proximityFaces      = 4
	proximityInvertMask = 8
	proximityInvert     = 16
	proximityNormalize  = 32
)

// weightProximityModifier sets the weight of each vertex in the group from its distance to the target, in world space: to the target's origin from the object's origin (Object Distance, the same for every vertex), or from the vertex to the nearest of the target mesh's vertices, edges or faces as chosen (Geometry Distance). The distance maps linearly from the lowest to the highest distance onto [0, 1], then through the falloff (inverted: one less it); the vertex's weight mixes towards that by its influence and with Normalize the results map onto [0, 1] by their least and greatest.
func weightProximityModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	g := slices.Index(groupNames(o, m), v.String("defgrp_name"))
	target := md.Objects["proximity_ob_target"]
	if g < 0 || target == nil {
		return m, nil
	}
	flags, mode := v.Int("proximity_flags"), v.Int("proximity_mode")
	mask, err := weightMask(o, m, md, flags&proximityInvertMask != 0)
	if err != nil {
		return nil, err
	}
	var dist func(p [3]float64) float64
	switch mode {
	case proximityObject:
		d := len3(sub3([3]float64{o.World[12], o.World[13], o.World[14]}, [3]float64{target.World[12], target.World[13], target.World[14]}))
		dist = func([3]float64) float64 { return d }
	case proximityGeometry:
		tm, _ := md.ReadMesh(target)
		if tm == nil {
			return nil, fmt.Errorf("the target %s has no mesh", target.Name)
		}
		if flags&(proximityVerts|proximityEdges|proximityFaces) == 0 {
			return m, nil
		}
		dist = tm.nearestDistance(target.World, flags)
	default:
		return nil, fmt.Errorf("proximity mode %d is not evaluated", mode)
	}
	lo, hi := v.Float("min_dist"), v.Float("max_dist")
	curve := curveMappingOf(v.Get("cmap_curve"))
	t := m.weightTable()
	nw := make([]float64, len(m.Positions))
	in := make([]bool, len(m.Positions))
	for i := range nw {
		var w float64
		if w, in[i] = t.get(i, g); !in[i] {
			continue
		}
		d := dist(o.World.Point(m.pos(int32(i))))
		x := 0.0
		switch {
		case hi != lo:
			x = (d - lo) / (hi - lo)
		case d > lo:
			x = 1
		}
		f, err := weightFalloff(v.Int("falloff_type"), max(0, min(1, x)), curve, vertexRandom(o.Name, i))
		if err != nil {
			return nil, err
		}
		if flags&proximityInvert != 0 {
			f = 1 - f
		}
		nw[i] = w + (f-w)*mask[i]
	}
	if flags&proximityNormalize != 0 {
		normalizeRange(nw, in)
	}
	for i := range nw {
		if in[i] {
			t.set(i, g, nw[i])
		}
	}
	return m.withWeights(t), nil
}

// nearestDistance returns a function giving the distance from a world-space point to the nearest of the mesh's vertices, edges or faces, as flags choose, the mesh placed by world.
func (m *Mesh) nearestDistance(world Mat4, flags int64) func(p [3]float64) float64 {
	ps := make([][3]float64, len(m.Positions))
	for i := range ps {
		ps[i] = world.Point(m.pos(int32(i)))
	}
	var tris [][3][3]float64
	if flags&proximityFaces != 0 {
		for f := range m.Faces() {
			for _, tr := range m.Triangles(f) {
				tris = append(tris, [3][3]float64{ps[m.CornerVerts[tr[0]]], ps[m.CornerVerts[tr[1]]], ps[m.CornerVerts[tr[2]]]})
			}
		}
	}
	var edges [][2]int32
	if flags&proximityEdges != 0 {
		edges = m.Edges
		if edges == nil {
			for k := range m.corners().edges {
				edges = append(edges, k)
			}
		}
	}
	return func(p [3]float64) float64 {
		best := math.Inf(1)
		if flags&proximityVerts != 0 {
			for _, q := range ps {
				best = min(best, len3(sub3(p, q)))
			}
		}
		for _, e := range edges {
			best = min(best, len3(sub3(p, closestOnSegment(p, ps[e[0]], ps[e[1]]))))
		}
		for _, tr := range tris {
			best = min(best, len3(sub3(p, closestOnTriangle(p, tr[0], tr[1], tr[2]))))
		}
		return best
	}
}

func closestOnSegment(p, a, b [3]float64) [3]float64 {
	d := sub3(b, a)
	l := dot3(d, d)
	if l == 0 {
		return a
	}
	t := max(0, min(1, dot3(sub3(p, a), d)/l))
	return add3(a, scale3(d, t))
}

// closestOnTriangle is the point of triangle abc nearest p, by the regions of the triangle's vertices, edges and face (Ericson, Real-Time Collision Detection, 5.1.5).
func closestOnTriangle(p, a, b, c [3]float64) [3]float64 {
	ab, ac, ap := sub3(b, a), sub3(c, a), sub3(p, a)
	d1, d2 := dot3(ab, ap), dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := sub3(p, b)
	d3, d4 := dot3(ab, bp), dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return add3(a, scale3(ab, d1/(d1-d3)))
	}
	cp := sub3(p, c)
	d5, d6 := dot3(ab, cp), dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return add3(a, scale3(ac, d2/(d2-d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return add3(b, scale3(sub3(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	den := 1 / (va + vb + vc)
	return add3(a, add3(scale3(ab, vb*den), scale3(ac, vc*den)))
}

// The Mask modifier's stored settings.
const (
	maskGroup    = 0
	maskArmature = 1

	maskInvert = 1
	maskSmooth = 2
)

// maskModifier keeps the vertices whose weight is above the threshold, in the vertex group or, in Armature mode, in any group named after a selected bone of the armature, or with Invert those that are not, with the edges and faces all of whose vertices it keeps. Smooth, which cuts faces at the threshold, is an error.
func maskModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&maskSmooth != 0 {
		return nil, errors.New("smooth masking is not evaluated")
	}
	thr := v.Float("threshold")
	names := groupNames(o, m)
	var groups []int
	switch mode := v.Int("mode"); mode {
	case maskGroup:
		g := slices.Index(names, v.String("vgroup"))
		if g < 0 {
			return m, nil
		}
		groups = []int{g}
	case maskArmature:
		rig := md.Objects["ob_arm"]
		if rig == nil {
			return m, nil
		}
		for _, b := range selectedBones(rig) {
			if g := slices.Index(names, b); g >= 0 {
				groups = append(groups, g)
			}
		}
	default:
		return nil, fmt.Errorf("mode %d is not evaluated", mode)
	}
	keep := make([]bool, len(m.Positions))
	for i := range keep {
		if i < len(m.Weights) {
			for _, w := range m.Weights[i] {
				if slices.Contains(groups, w.Group) && float64(w.Weight) > thr {
					keep[i] = true
				}
			}
		}
		if flag&maskInvert != 0 {
			keep[i] = !keep[i]
		}
	}
	return m.keepVertices(keep), nil
}

// selectedBones names the armature object's selected bones: those whose pose channel, or before Blender 5.0 whose bone, is marked selected.
func selectedBones(rig *Object) []string {
	var out []string
	for _, pc := range rig.Value.Get("pose").List("chanbase") {
		if pc.Int("flag")&64 != 0 || pc.Get("bone").Int("flag")&1 != 0 {
			out = append(out, pc.String("name"))
		}
	}
	return out
}

// keepVertices returns m with only the marked vertices, renumbered in order, and the edges and faces all of whose vertices are kept, each with its data and attributes.
func (m *Mesh) keepVertices(keep []bool) *Mesh {
	index := make([]int32, len(m.Positions))
	var verts []int32
	for i, k := range keep {
		index[i] = -1
		if k {
			index[i] = int32(len(verts))
			verts = append(verts, int32(i))
		}
	}
	out := m.shell()
	for _, i := range verts {
		out.Positions = append(out.Positions, m.Positions[i])
		if m.Weights != nil {
			out.Weights = append(out.Weights, slices.Clone(m.Weights[i]))
		}
	}
	var edges, faces []int32
	for i, e := range m.Edges {
		if index[e[0]] >= 0 && index[e[1]] >= 0 {
			edges = append(edges, int32(i))
			out.Edges = append(out.Edges, [2]int32{index[e[0]], index[e[1]]})
			if m.SharpEdges != nil {
				out.SharpEdges = append(out.SharpEdges, m.SharpEdges[i])
			}
		}
	}
	var corners []int32
	out.FaceOffsets = []int32{0}
	for f := range m.Faces() {
		a, b := m.Face(f)
		whole := true
		for c := a; c < b; c++ {
			whole = whole && index[m.CornerVerts[c]] >= 0
		}
		if !whole {
			continue
		}
		for c := a; c < b; c++ {
			corners = append(corners, int32(c))
			out.CornerVerts = append(out.CornerVerts, index[m.CornerVerts[c]])
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(corners)))
		faces = append(faces, int32(f))
		if m.SharpFaces != nil {
			out.SharpFaces = append(out.SharpFaces, m.SharpFaces[f])
		}
		if m.MaterialIndex != nil {
			out.MaterialIndex = append(out.MaterialIndex, m.MaterialIndex[f])
		}
		if m.faceStrength != nil {
			out.faceStrength = append(out.faceStrength, m.faceStrength[f])
		}
	}
	if len(out.FaceOffsets) == 1 {
		out.FaceOffsets = nil
	}
	for _, uv := range m.UVs {
		out.UVs = append(out.UVs, UVMap{Name: uv.Name, Data: permute(uv.Data, corners)})
	}
	for _, col := range m.Colors {
		c := ColorAttribute{Name: col.Name, Corner: col.Corner}
		if col.Corner {
			c.Data = permute(col.Data, corners)
		} else {
			c.Data = permute(col.Data, verts)
		}
		out.Colors = append(out.Colors, c)
	}
	if len(m.CustomNormals) == len(m.CornerVerts) {
		out.CustomNormals = permute(m.CustomNormals, corners)
	} else if len(m.CustomNormalData) == len(m.CornerVerts) {
		// Fan-space normals depend on the faces around them; carry them as the normals they decode to.
		ns := m.CornerNormals(m.version)
		out.CustomNormals = permute(ns, corners)
	}
	for _, sk := range m.ShapeKeys {
		k := sk
		k.Positions = permute(sk.Positions, verts)
		out.ShapeKeys = append(out.ShapeKeys, k)
	}
	out.EdgeCrease, out.EdgeBevelWeight, out.Seams = pick(m.EdgeCrease, edges), pick(m.EdgeBevelWeight, edges), pick(m.Seams, edges)
	out.VertexCrease, out.VertexBevelWeight = pick(m.VertexCrease, verts), pick(m.VertexBevelWeight, verts)
	out.Attributes = pickAttributes(pickAttributes(pickAttributes(pickAttributes(m.Attributes, "point", verts), "edge", edges), "face", faces), "corner", corners)
	return out
}
