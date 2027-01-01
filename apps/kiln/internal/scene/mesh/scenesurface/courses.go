package scenesurface

import (
	"math"
	"slices"
)

// bond is how the courses of a wall lie: rise of them to the metre, and at a height y rise*y + foot of them are below. It is zero for what has no courses of its own.
type bond struct{ rise, foot float64 }

// laying is a part laid in courses of s, whose repeat covers repeat metres.
type laying struct {
	pos    []vec
	tri    []int
	shells []shell
	s      Surface
	repeat float64
	// of are the shells' own surfaces, of which only those of s are laid in courses, or nil where all are of s.
	of []Surface
}

const (
	// beside is how far apart two walls may stand to count as one structure.
	beside = 0.03
	// snug is how far from a whole course a wall's foot or top may lie, in courses, for its own courses to be stretched to it. Beyond that its neighbours' courses would no longer meet it.
	snug = 0.2
)

// standing is one wall: its box, and the heights at which it begins, ends or has a ledge, a sill or a lintel, by how much they count.
type standing struct {
	part, shell int
	lo, hi      vec
	levels      map[float64]float64
}

// bonds finds the courses of each shell of parts, none for a part that is nil: a whole number of them between the foot and the top, as high as the surface's own or a little more or less. Walls that stand side by side share their height, so their courses run on round the corner.
func bonds(parts []*laying) [][]bond {
	out := make([][]bond, len(parts))
	var walls []standing
	for i, p := range parts {
		if p == nil {
			continue
		}
		out[i] = make([]bond, len(p.shells))
		at := make([]int, len(p.shells))
		for k := range p.shells {
			if at[k] = -1; p.shells[k].walled(p.s, p.repeat) && (p.of == nil || p.of[k] == p.s) {
				at[k] = len(walls)
				inf := math.Inf(1)
				walls = append(walls, standing{part: i, shell: k, lo: vec{inf, inf, inf}, hi: vec{-inf, -inf, -inf}, levels: map[float64]float64{}})
			}
		}
		flat := make([]float64, len(walls))
		for t, k := range p.tri {
			if at[k] < 0 {
				continue
			}
			w := &walls[at[k]]
			c := p.pos[3*t : 3*t+3]
			for _, q := range c {
				for a := range 3 {
					w.lo[a], w.hi[a] = min(w.lo[a], q[a]), max(w.hi[a], q[a])
				}
			}
			n := cross(sub(c[1], c[0]), sub(c[2], c[0]))
			if l := length(n); math.Abs(n[1]) > 0.999*l && l > 0 {
				w.levels[math.Round(c[0][1]*1e4)/1e4] += l
				flat[at[k]] += l
			}
		}
		for _, j := range at {
			if j < 0 {
				continue
			}
			w := &walls[j]
			for y := range w.levels {
				w.levels[y] /= flat[j]
			}
			w.levels[w.lo[1]]++
			w.levels[w.hi[1]]++
		}
	}
	group := make([]int, len(walls))
	for i := range group {
		group[i] = i
	}
	find := func(i int) int {
		for group[i] != i {
			i = group[i]
		}
		return i
	}
	for i := range walls {
		for j := range i {
			a, b := &walls[i], &walls[j]
			if parts[a.part].s != parts[b.part].s || parts[a.part].repeat != parts[b.part].repeat {
				continue
			}
			near := true
			for k := range 3 {
				near = near && a.lo[k] <= b.hi[k]+beside && b.lo[k] <= a.hi[k]+beside
			}
			if x, y := find(i), find(j); near && x != y {
				group[max(x, y)] = min(x, y)
			}
		}
	}
	members := map[int][]*standing{}
	for i := range walls {
		members[find(i)] = append(members[find(i)], &walls[i])
	}
	for _, ws := range members {
		p := parts[ws[0].part]
		base, h := courseHeight(ws, p.repeat/courses[p.s][1])
		for _, w := range ws {
			tall := w.hi[1] - w.lo[1]
			if tall < h/2 {
				continue
			}
			from, to := (w.lo[1]-base)/h, (w.hi[1]-base)/h
			if r := math.Round(from); math.Abs(r-from) < snug {
				from = r
			}
			if r := math.Round(to); math.Abs(r-to) < snug && r > from {
				to = r
			}
			rise := (to - from) / tall
			out[w.part][w.shell] = bond{rise, from - rise*w.lo[1]}
		}
	}
	return out
}

// courseHeight is the height of the courses that suits the walls ws best and where the first of them begins, for courses that are usual metres high by themselves.
func courseHeight(ws []*standing, usual float64) (base, h float64) {
	base = math.Inf(1)
	levels := map[float64]float64{}
	for _, w := range ws {
		base = min(base, w.lo[1])
		for y, by := range w.levels {
			levels[y] += by
		}
	}
	type level struct{ up, weight float64 }
	var all []level
	sum := 0.0
	for y, by := range levels {
		all = append(all, level{y - base, by})
	}
	slices.SortFunc(all, func(a, b level) int {
		if a.up < b.up {
			return -1
		}
		return 1
	})
	for _, l := range all {
		sum += l.weight
	}
	h, least := usual, math.Inf(1)
	try := func(c float64) {
		miss := 0.5 * sum * math.Pow(math.Log(c/usual), 2)
		for _, l := range all {
			d := l.up/c - math.Round(l.up/c)
			miss += l.weight * d * d
		}
		if miss < least-1e-9 {
			h, least = c, miss
		}
	}
	for _, l := range all {
		if l.weight < 1 || l.up < usual/2 {
			continue
		}
		try(l.up / max(1, math.Round(l.up/usual)))
		for n := math.Ceil(l.up / (1.25 * usual)); n <= l.up/(0.8*usual); n++ {
			try(l.up / n)
		}
	}
	return base, h
}

// The least a piece of stone measures in metres to be a wall, a ring wall and a building.
const (
	wallLong, wallHigh = 1.5, 0.35
	ringWide, ringHigh = 0.8, 0.35
	hallLong, hallHigh = 2.5, 1.8
)

// builtWalls tells which shells of pos are walls by their shape alone: large, upright and flat, or a hollow cylinder. A boulder and a statue are not flat, a worktop and a step not high, and a pedestal or a gravestone is one stone.
func builtWalls(pos []vec, tri []int, shells []shell) []bool {
	type sum struct {
		lo, hi, mid, from          vec
		volume, sides, inner, flat float64
		any                        bool
	}
	of := make([]sum, len(shells))
	inf := math.Inf(1)
	for i := range of {
		of[i].lo, of[i].hi = vec{inf, inf, inf}, vec{-inf, -inf, -inf}
	}
	for t, i := range tri {
		s, c := &of[i], pos[3*t:3*t+3]
		if !s.any {
			s.any, s.from = true, c[0]
		}
		for _, q := range c {
			for a := range 3 {
				s.lo[a], s.hi[a] = min(s.lo[a], q[a]), max(s.hi[a], q[a])
			}
		}
		s.volume += dot(sub(c[0], s.from), cross(sub(c[1], s.from), sub(c[2], s.from))) / 6
		n := cross(sub(c[1], c[0]), sub(c[2], c[0]))
		l := length(n)
		if l == 0 || math.Abs(n[1]) > capped*l {
			continue
		}
		s.sides += l
		for k := range s.mid {
			s.mid[k] += l * (c[0][k] + c[1][k] + c[2][k]) / 3
		}
		if math.Abs(n[1]) < 0.06*l && slices.ContainsFunc(shells[i].axes[:], func(a vec) bool { return math.Abs(dot(a, n)) > 0.995*l }) {
			s.flat += l
		}
	}
	for i := range of {
		if of[i].sides > 0 {
			for k := range of[i].mid {
				of[i].mid[k] /= of[i].sides
			}
		}
	}
	round := make([]float64, len(shells))
	up := vec{0, 1, 0}
	for t, i := range tri {
		s, c := &of[i], pos[3*t:3*t+3]
		n := cross(sub(c[1], c[0]), sub(c[2], c[0]))
		l := length(n)
		if l == 0 || math.Abs(n[1]) > capped*l {
			continue
		}
		m := sub(vec{(c[0][0] + c[1][0] + c[2][0]) / 3, 0, (c[0][2] + c[1][2] + c[2][2]) / 3}, s.mid)
		d := dot(flat(n, up), flat(m, up))
		round[i] += l * math.Abs(d)
		if d < -0.9 {
			s.inner += l
		}
	}
	out := make([]bool, len(shells))
	for i := range shells {
		s, o := &of[i], &shells[i]
		if s.sides == 0 {
			continue
		}
		// The shell's own axes measure a wall that stands askew.
		high, wide := s.hi[1]-s.lo[1], []float64{}
		box := 1.0
		for k, a := range o.axes {
			box *= o.size[k]
			if math.Abs(a[1]) < 0.1 {
				wide = append(wide, o.size[k])
			}
		}
		if len(wide) != 2 || box <= 0 {
			continue
		}
		long, thick := max(wide[0], wide[1]), min(wide[0], wide[1])
		fill := math.Abs(s.volume) / box
		if s.flat > 0.7*s.sides {
			hollow := fill < 0.45 && thick > 1
			out[i] = long >= wallLong && high >= wallHigh && (thick <= 0.6*high || hollow) || long >= hallLong && high >= hallHigh
			continue
		}
		out[i] = round[i] > roundest*s.sides && thick >= ringWide && high >= ringHigh && high > 0.3*thick && s.inner > 0.25*s.sides
	}
	return out
}
