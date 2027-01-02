package scenesurface

import (
	"cmp"
	"math"
	"slices"
)

// unfolds reports whether the tile of s is one run of strokes that goes on round a rounded corner.
func unfolds(s Surface) bool { return s == Brushed }

// gentlest and sharpest are the turns in radians between which two faces are the facets of one rounded corner: less is one plane and more an edge, where strokes may break off.
const (
	gentlest = 0.01
	sharpest = 0.5
)

// hinge is the edge from p to q along which the flat faces a and b meet in a rounded corner, each given by its first triangle.
type hinge struct {
	a, b int
	p, q vec
	// along is the direction of the edge.
	along vec
}

// unfold lays the faces that rounded corners join as one sheet folded out flat, so that the strokes of a brush run on round a corner where put turns them on the spot. Where a ring of faces closes, the strokes break off at an edge they run along if there is one. What curves both ways, as a ball, cannot be folded out and stays as put laid it.
func (l *laid) unfold(pos []vec, tri []int, shells []shell, repeat float64) {
	n := len(tri)
	normal, area := make([]vec, n), make([]float64, n)
	parent := make([]int, n)
	find := func(t int) int {
		for parent[t] != t {
			parent[t] = parent[parent[t]]
			t = parent[t]
		}
		return t
	}
	for t := range n {
		c := cross(sub(pos[3*t+1], pos[3*t]), sub(pos[3*t+2], pos[3*t]))
		normal[t], area[t], parent[t] = unit(c), length(c)/2, t
	}
	join := func(a, b int) {
		if x, y := find(a), find(b); x != y {
			parent[max(x, y)] = min(x, y)
		}
	}
	// Faces in one plane are one, also where a cut left them without a whole edge in common.
	type plane struct {
		shell, x, y, z, far int
	}
	planes := map[plane]int{}
	for t := range n {
		if area[t] < 1e-14 {
			continue
		}
		c, size := normal[t], shells[tri[t]].size[2]
		k := plane{tri[t], int(math.Round(c[0] * 200)), int(math.Round(c[1] * 200)), int(math.Round(c[2] * 200)), int(math.Round(dot(pos[3*t], c) / (1e-3*size + 1e-9)))}
		if o, ok := planes[k]; ok {
			join(o, t)
		} else {
			planes[k] = t
		}
	}
	first := map[[2]vec]int{}
	var hinges []hinge
	for t := range n {
		if area[t] < 1e-14 {
			continue
		}
		for k := range 3 {
			p, q := pos[3*t+k], pos[3*t+(k+1)%3]
			if slices.Compare(p[:], q[:]) > 0 {
				p, q = q, p
			}
			o, ok := first[[2]vec{p, q}]
			if !ok {
				first[[2]vec{p, q}] = t
				continue
			}
			switch turn := math.Atan2(length(cross(normal[o], normal[t])), dot(normal[o], normal[t])); {
			case turn < gentlest:
				join(o, t)
			case turn < sharpest:
				hinges = append(hinges, hinge{o, t, p, q, unit(sub(q, p))})
			}
		}
	}
	// A face whose rounded edges meet at a corner at an angle belongs to a ball or a saddle.
	type corner struct {
		face int
		at   vec
	}
	edges := map[corner]vec{}
	crossed := map[corner]bool{}
	for i := range hinges {
		h := &hinges[i]
		h.a, h.b = find(h.a), find(h.b)
		for _, c := range [4]corner{{h.a, h.p}, {h.a, h.q}, {h.b, h.p}, {h.b, h.q}} {
			if e, ok := edges[c]; !ok {
				edges[c] = h.along
			} else if math.Abs(dot(e, h.along)) < 0.97 {
				crossed[c] = true
			}
		}
	}
	joined := make([][]int, n)
	for i, h := range hinges {
		if h.a == h.b || crossed[corner{h.a, h.p}] || crossed[corner{h.a, h.q}] || crossed[corner{h.b, h.p}] || crossed[corner{h.b, h.q}] {
			continue
		}
		joined[h.a] = append(joined[h.a], i)
		joined[h.b] = append(joined[h.b], i)
	}
	whole := make([]float64, n)
	for t := range n {
		whole[find(t)] += area[t]
	}
	var faces []int
	for f := range n {
		if len(joined[f]) > 0 {
			faces = append(faces, f)
		}
	}
	slices.SortStableFunc(faces, func(a, b int) int { return cmp.Compare(whole[b], whole[a]) })
	// sheet is where a face lies on the tile: U and V grow along u and v, and the world's origin would lie at the place at.
	type sheet struct {
		u, v vec
		at   [2]float64
	}
	sheets := make(map[int]sheet, len(faces))
	for _, seed := range faces {
		if _, ok := sheets[seed]; ok {
			continue
		}
		o, m := &shells[tri[seed]], normal[seed]
		_, v := o.side(m)
		d := dot(v, m)
		v = unit(vec{v[0] - m[0]*d, v[1] - m[1]*d, v[2] - m[2]*d})
		sheets[seed] = sheet{cross(m, v), v, o.offset}
		// The edges that the strokes cross are folded out before those they run along.
		var over, beside []int
		reach := func(f int) {
			for _, i := range joined[f] {
				if math.Abs(dot(sheets[f].v, hinges[i].along)) < 0.7 {
					over = append(over, i)
				} else {
					beside = append(beside, i)
				}
			}
		}
		for reach(seed); len(over)+len(beside) > 0; {
			next := &over
			if len(over) == 0 {
				next = &beside
			}
			h := hinges[(*next)[0]]
			*next = (*next)[1:]
			from, to := h.a, h.b
			if _, ok := sheets[from]; !ok {
				from, to = to, from
			}
			if _, ok := sheets[to]; ok {
				continue
			}
			s := sheets[from]
			fold := func(d vec) vec {
				along, aside, out := dot(d, h.along), dot(d, cross(normal[from], h.along)), cross(normal[to], h.along)
				return vec{h.along[0]*along + out[0]*aside, h.along[1]*along + out[1]*aside, h.along[2]*along + out[2]*aside}
			}
			r := sheet{u: fold(s.u), v: fold(s.v)}
			r.at = [2]float64{s.at[0] + (dot(h.p, s.u)-dot(h.p, r.u))/repeat, s.at[1] + (dot(h.p, s.v)-dot(h.p, r.v))/repeat}
			sheets[to] = r
			reach(to)
		}
	}
	for t := range n {
		s, ok := sheets[find(t)]
		if !ok {
			continue
		}
		l.u[t], l.v[t] = s.u, s.v
		for k := range 3 {
			l.uv[3*t+k] = [2]float64{dot(pos[3*t+k], s.u)/repeat + s.at[0], dot(pos[3*t+k], s.v)/repeat + s.at[1]}
		}
	}
}
