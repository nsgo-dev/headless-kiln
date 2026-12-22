package blend

// The Normal Edit and Weighted Normal modifiers, which set custom normals. This file was written from the Blender manual (Modeling > Modifiers > Normals > Normal Edit and Weighted Normal) and from the corner normals Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// The Normal Edit modifier's stored settings.
const (
	normalEditRadial      = 0
	normalEditDirectional = 1

	normalEditInvertGroup = 1
	normalEditParallel    = 2
	normalEditKeepFaces   = 4

	normalMixCopy = 0
	normalMixAdd  = 1
	normalMixSub  = 2
	normalMixMul  = 3
)

// groupMembers returns each vertex's weight in the named vertex group and whether it is in the group, and false when there is no such group.
func groupMembers(o *Object, m *Mesh, name string) ([]float64, []bool, bool) {
	g := slices.Index(groupNames(o, m), name)
	if name == "" || g < 0 {
		return nil, nil, false
	}
	w, in := make([]float64, len(m.Positions)), make([]bool, len(m.Positions))
	for v := range w {
		if v < len(m.Weights) {
			for _, x := range m.Weights[v] {
				if x.Group == g {
					w[v], in[v] = float64(x.Weight), true
				}
			}
		}
	}
	return w, in, true
}

// normalEditModifier sets each corner's custom normal:
//
//   - Radial without a target points it from the offset through the vertex, the offset vertex's coordinates divided by the squares of the mesh's bounding box half extents, as from an ellipsoid of the box's shape; with a target it points from the target's origin to the vertex, the offset ignored.
//   - Directional points it from half the vertex's position towards the target's origin, or with Parallel Normals along the line from the object's origin to the target's; without a target the normals are left as they are.
//
// The new normal is copied, added to the old one, has the old one taken from it or is multiplied by it component-wise, then turned from the old normal towards that by the mix factor times the vertex's weight, at most the maximum angle. Unless Lock Polygon Normals is on, a face whose corners' new normals point on the whole away from it is turned over.
func normalEditModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	mode, flag, mix := v.Int("mode"), v.Int("flag"), v.Int("mix_mode")
	if mode != normalEditRadial && mode != normalEditDirectional {
		return nil, fmt.Errorf("mode %d is not evaluated", mode)
	}
	if mix < normalMixCopy || mix > normalMixMul {
		return nil, fmt.Errorf("mix mode %d is not evaluated", mix)
	}
	target := md.Objects["target"]
	if mode == normalEditDirectional && target == nil {
		return m, nil
	}
	var aim [3]float64
	if target != nil {
		inv, _ := o.World.Inverse()
		aim = inv.Point([3]float64{target.World[12], target.World[13], target.World[14]})
	}
	off := v.Floats("offset")
	offset := [3]float64{at(off, 0), at(off, 1), at(off, 2)}
	var size [3]float64
	if mode == normalEditRadial && target == nil {
		lo, hi := m.bounds()
		for k := range 3 {
			size[k] = (hi[k] - lo[k]) / 2
			if size[k] <= 0 {
				return nil, errors.New("radial normals of a mesh flat along an axis are not evaluated")
			}
		}
	}
	weights, _, hasGroup := groupMembers(o, m, v.String("defgrp_name"))
	factor, limit := v.Float("mix_factor"), v.Float("mix_limit")
	old := m.CornerNormals(m.version)
	out := *m
	out.CustomNormals = make([][3]float32, len(m.CornerVerts))
	out.CustomNormalData = nil
	result := make([][3]float64, len(m.CornerVerts))
	for c, vert := range m.CornerVerts {
		p := m.pos(vert)
		var n [3]float64
		switch {
		case mode == normalEditRadial && target != nil:
			n = sub3(p, aim)
		case mode == normalEditRadial:
			d := sub3(p, offset)
			n = [3]float64{d[0] / (size[0] * size[0]), d[1] / (size[1] * size[1]), d[2] / (size[2] * size[2])}
		case flag&normalEditParallel != 0:
			n = aim
		default:
			n = sub3(aim, scale3(p, 0.5))
		}
		n = norm3(n)
		o3 := f64(old[c])
		switch mix {
		case normalMixAdd:
			n = norm3(add3(o3, n))
		case normalMixSub:
			n = norm3(sub3(n, o3))
		case normalMixMul:
			n = norm3([3]float64{o3[0] * n[0], o3[1] * n[1], o3[2] * n[2]})
		}
		t := factor
		if hasGroup {
			w := weights[vert]
			if flag&normalEditInvertGroup != 0 {
				w = 1 - w
			}
			t *= w
		}
		if a := angle3(o3, n); a > 0 && a*t > limit {
			t = limit / a
		}
		result[c] = slerp3(o3, n, t)
	}
	if flag&normalEditKeepFaces == 0 {
		flip := make([]bool, m.Faces())
		anyFlip := false
		for f := range m.Faces() {
			a, b := m.Face(f)
			fn := m.faceNormal(f)
			s := 0.0
			for c := a; c < b; c++ {
				s += dot3(result[c], fn)
			}
			flip[f] = s < 0
			anyFlip = anyFlip || flip[f]
		}
		if anyFlip {
			order := out.turnFaces(flip)
			turned := make([][3]float64, len(result))
			for c, s := range order {
				turned[c] = result[s]
			}
			result = turned
		}
	}
	for c, n := range result {
		out.CustomNormals[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
	}
	out.storeCustomNormals()
	return &out, nil
}

// turnFaces turns over the faces flip marks in place, each keeping its first corner and running the rest backwards, carrying the corners' data along, and returns the corner each corner now copies.
func (m *Mesh) turnFaces(flip []bool) []int32 {
	order := make([]int32, len(m.CornerVerts))
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			order[c] = int32(c)
		}
		if flip[f] {
			for c := a + 1; c < b; c++ {
				order[c] = int32(b - (c - a))
			}
		}
	}
	m.CornerVerts = permute(m.CornerVerts, order)
	uvs := make([]UVMap, len(m.UVs))
	for i, uv := range m.UVs {
		uvs[i] = UVMap{Name: uv.Name, Data: permute(uv.Data, order)}
	}
	m.UVs = uvs
	cols := make([]ColorAttribute, len(m.Colors))
	for i, col := range m.Colors {
		cols[i] = col
		if col.Corner {
			cols[i].Data = permute(col.Data, order)
		}
	}
	m.Colors = cols
	m.Attributes = pickAttributes(m.Attributes, "corner", order)
	return order
}

func permute[T any](s []T, order []int32) []T {
	out := make([]T, len(order))
	for i, o := range order {
		out[i] = s[o]
	}
	return out
}

// slerp3 turns unit vector a towards unit vector b by the fraction t of the angle between them.
func slerp3(a, b [3]float64, t float64) [3]float64 {
	th := angle3(a, b)
	if th < 1e-9 {
		return b
	}
	s := math.Sin(th)
	if s < 1e-9 {
		return norm3(add3(scale3(a, 1-t), scale3(b, t)))
	}
	return norm3(add3(scale3(a, math.Sin((1-t)*th)/s), scale3(b, math.Sin(t*th)/s)))
}

func f64(p [3]float32) [3]float64 { return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])} }

// bounds is the mesh's bounding box.
func (m *Mesh) bounds() (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for v := range m.Positions {
		p := m.pos(int32(v))
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return lo, hi
}

// The Weighted Normal modifier's stored settings.
const (
	weightedArea      = 0
	weightedAngle     = 1
	weightedAreaAngle = 2

	weightedKeepSharp    = 1
	weightedInvertGroup  = 2
	weightedFaceStrength = 4
)

// weightedNormalModifier sets each smooth corner's custom normal to the sum of the normals of the faces around its vertex (around its fan, split by sharp edges and flat faces, with Keep Sharp), each weighted by its value, its area, its corner angle or both multiplied, times a factor for its rank: the faces ranked by value, largest first, a new rank starting where a value is more than the threshold below the first of the rank before. The factor is k to the rank, k being 50 over Weight up to 50 and above it the smaller of that and 2/(Weight-50); a Weight of 100 counts only the first rank and of 1 only the last. With Face Influence only the faces of the strongest face strength around the vertex count. The vertex group, inverted or not, limits it to its vertices; flat faces keep their face normal.
func weightedNormalModifier(o *Object, m *Mesh, md Modifier) (*Mesh, error) {
	v := md.Value
	mode, flag := v.Int("mode"), v.Int("flag")
	if mode < weightedArea || mode > weightedAreaAngle {
		return nil, fmt.Errorf("weighting mode %d is not evaluated", mode)
	}
	weight, thresh := int(v.Int("weight")), v.Float("thresh")
	_, member, hasGroup := groupMembers(o, m, v.String("defgrp_name"))
	affected := func(vert int32) bool {
		if !hasGroup {
			return true
		}
		return member[vert] != (flag&weightedInvertGroup != 0)
	}
	old := m.CornerNormals(m.version)
	t := m.corners()
	fn := m.faceNormals()
	area := make([]float64, m.Faces())
	for f := range area {
		area[f] = m.faceArea(f)
	}
	// Group the corners: by fan with Keep Sharp, else by vertex.
	group := make([]int32, len(m.CornerVerts))
	if flag&weightedKeepSharp != 0 {
		fs := m.newFans(true, 0)
		for c := range group {
			group[c] = fs.find(int32(c))
		}
	} else {
		first := map[int32]int32{}
		for c, vert := range m.CornerVerts {
			if _, ok := first[vert]; !ok {
				first[vert] = int32(c)
			}
			group[c] = first[vert]
		}
	}
	type entry struct {
		value float64
		face  int32
	}
	members := map[int32][]int32{}
	for c := range m.CornerVerts {
		f := t.face[c]
		if m.SharpFaces != nil && m.SharpFaces[f] {
			continue
		}
		members[group[c]] = append(members[group[c]], int32(c))
	}
	k := 1.0
	switch w := float64(weight); {
	case weight < 50:
		k = 50 / w
	case weight > 50:
		k = 1 / max(w/50, (w-50)/2)
	}
	out := *m
	out.CustomNormals = make([][3]float32, len(m.CornerVerts))
	out.CustomNormalData = nil
	copy(out.CustomNormals, old)
	for _, cs := range members {
		if !affected(m.CornerVerts[cs[0]]) {
			continue
		}
		strongest := int32(math.MinInt32)
		if flag&weightedFaceStrength != 0 {
			for _, c := range cs {
				strongest = max(strongest, m.strength(t.face[c]))
			}
		}
		var es []entry
		for _, c := range cs {
			f := t.face[c]
			if flag&weightedFaceStrength != 0 && m.strength(f) != strongest {
				continue
			}
			val := area[f]
			switch mode {
			case weightedAngle:
				val = m.cornerAngle(t, c)
			case weightedAreaAngle:
				val *= m.cornerAngle(t, c)
			}
			es = append(es, entry{val, f})
		}
		slices.SortStableFunc(es, func(a, b entry) int {
			switch {
			case a.value > b.value:
				return -1
			case a.value < b.value:
				return 1
			}
			return 0
		})
		ranks := make([]int, len(es))
		head, rank := 0.0, 0
		for i, e := range es {
			if i == 0 {
				head = e.value
			} else if head-e.value > thresh {
				rank++
				head = e.value
			}
			ranks[i] = rank
		}
		var sum [3]float64
		for i, e := range es {
			var w float64
			switch {
			case weight >= 100:
				if ranks[i] == 0 {
					w = e.value
				}
			case weight <= 1:
				if ranks[i] == rank {
					w = e.value
				}
			default:
				w = e.value * math.Pow(k, float64(ranks[i]))
			}
			sum = add3(sum, scale3(fn[e.face], w))
		}
		n := norm3(sum)
		if n == ([3]float64{}) {
			continue
		}
		for _, c := range cs {
			out.CustomNormals[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
		}
	}
	for f := range m.Faces() {
		if m.SharpFaces != nil && m.SharpFaces[f] {
			n := fn[f]
			a, b := m.Face(f)
			for c := a; c < b; c++ {
				out.CustomNormals[c] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
			}
		}
	}
	out.storeCustomNormals()
	return &out, nil
}

// faceArea is face f's vector area: half the length of its Newell normal before normalising.
func (m *Mesh) faceArea(f int) float64 {
	a, b := m.Face(f)
	var n [3]float64
	for c := a; c < b; c++ {
		d := c + 1
		if d == b {
			d = a
		}
		p, q := m.pos(m.CornerVerts[c]), m.pos(m.CornerVerts[d])
		n[0] += (p[1] - q[1]) * (p[2] + q[2])
		n[1] += (p[2] - q[2]) * (p[0] + q[0])
		n[2] += (p[0] - q[0]) * (p[1] + q[1])
	}
	return len3(n) / 2
}

// strength is face f's Weighted Normal face strength, medium (0) when the mesh has none.
func (m *Mesh) strength(f int32) int32 {
	if int(f) < len(m.faceStrength) {
		return m.faceStrength[f]
	}
	return 0
}

// storeCustomNormals rounds the mesh's custom normals as Blender stores the ones a modifier sets: each smooth corner's normal in its fan's frame, as a 16-bit fraction of the fan's polar angle and of the turn about the pole, an azimuth within about 0.014 radians (a cosine within 1e-4) of the first edge's taken as on it.
func (m *Mesh) storeCustomNormals() {
	if len(m.CustomNormals) != len(m.CornerVerts) {
		return
	}
	fs := m.newFans(true, 0)
	base := m.fanNormals(fs)
	t := fs.t
	done := make([]bool, len(m.CornerVerts))
	quantize := func(x float64) int16 { return int16(math.Round(max(-1, min(1, x)) * 32767)) }
	for c := range m.CornerVerts {
		if done[c] || fs.flat[t.face[c]] {
			continue
		}
		fan, closed := m.fanOrder(fs, int32(c))
		for _, d := range fan {
			done[d] = true
		}
		sp := m.fanSpace(fs, fan, closed, base[fan[0]])
		for _, d := range fan {
			n := norm3(f64(m.CustomNormals[d]))
			if n == ([3]float64{}) {
				continue
			}
			theta := angle3(sp.pole, n)
			l := sub3(n, scale3(sp.pole, dot3(n, sp.pole)))
			phi := math.Atan2(dot3(l, sp.y), dot3(l, sp.x))
			if math.Cos(phi) >= 1-1e-4 {
				phi = 0
			}
			if phi < 0 {
				phi += 2 * math.Pi
			}
			a := theta / sp.polar
			if theta > sp.polar {
				a = (theta - 2*math.Pi) / (2*math.Pi - sp.polar)
			}
			b := phi / sp.span
			if phi > sp.span {
				b = (phi - 2*math.Pi) / (2*math.Pi - sp.span)
			}
			if got, ok := sp.decode([2]int16{quantize(a), quantize(b)}); ok {
				m.CustomNormals[d] = [3]float32{float32(got[0]), float32(got[1]), float32(got[2])}
			}
		}
	}
}
