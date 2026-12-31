package sceneuvslim

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

const (
	// maxSteps bounds the steps a chart is laid out in, which charts that keep their shape well take five to fifteen of, and apartSteps the dearer ones that keep one from lying over itself.
	maxSteps   = 40
	apartSteps = 30
	// giveUp is the part of what a chart's stretch is over the limit that a step has to win for the chart to be laid out further instead of being cut.
	giveUp = 0.15
	// mostCrossings bounds the places looked for where a chart's outline crosses itself; one with that many is cut without trying to keep it apart. mostHeld is the share of the outline that may stop at another part of it.
	mostCrossings = 64
	mostHeld      = 0.2
	// sweepSeeds is how many far ends of a set of faces it is swept from for a place to cut it, leastShare the share of its area either side of the cut has at least, and clashCost how much dearer a cut is that leaves together all that lies over one another.
	sweepSeeds = 6
	leastShare = 0.04
	clashCost  = 3
	// joinRounds bounds how often charts are joined again to a neighbour no smaller than they are. crumbShare is the share of its area up to which one is joined across a crease as well.
	joinRounds = 4
	crumbShare = 0.01
)

// Chart is a set of faces laid out flat: Tris are its triangles over UV, in the order of Faces.
type Chart struct {
	Faces   []int32
	Tris    [][3]int32
	UV      [][2]float64
	Stretch float64
	// Whole is false for a chart that could not be laid out without turning a triangle over, and Clear false for one that lies over itself.
	Whole, Clear bool

	clash [][2]int32 // where it lies over itself: the triangles, as places in Faces, whose sides on the boundary cross
}

// Charts cuts the surface into charts, each laid out with a stretch of at most limit, no triangle turned over and nowhere over itself. A set of joined faces that cannot be laid out so is cut in two where its seam is short for what it separates, as where a limb meets a body, and creases draw the seams. Then those that keep within the limit together with a neighbour are joined to it again.
func (s *Surface) Charts(limit float64) []Chart {
	var done []Chart
	for sets := s.Pieces(nil); len(sets) > 0; {
		charts := make([]*Chart, len(sets))
		halves := make([][][]int32, len(sets))
		Parallel(len(sets), func(i int) {
			c, ok := s.layOut(sets[i], limit, true)
			if ok || len(sets[i]) == 1 {
				charts[i] = &c
				return
			}
			halves[i] = s.halve(sets[i], c.clash)
		})
		sets = nil
		for i := range charts {
			if charts[i] != nil {
				done = append(done, *charts[i])
			}
			sets = append(sets, halves[i]...)
		}
	}
	done = s.rejoin(done, limit)
	slices.SortFunc(done, func(a, b Chart) int { return int(a.Faces[0] - b.Faces[0]) })
	return done
}

// rejoin joins charts that a neighbour has room for to it, the smallest first, and across creases only what is a crumb beside it.
func (s *Surface) rejoin(charts []Chart, limit float64) []Chart {
	stuck := make([]bool, len(charts))
	in := make([]int32, len(s.tris))
	for range joinRounds {
		area := make([]float64, len(charts))
		order := make([]int32, len(charts))
		for i, c := range charts {
			order[i] = int32(i)
			for _, t := range c.Faces {
				in[t] = int32(i)
				area[i] += s.area[t]
			}
		}
		slices.SortStableFunc(order, func(a, b int32) int { return cmp.Compare(area[a], area[b]) })
		// into[c] is the chart that c is to join, and guests those that are to join a chart, the ones that share the most of their outline first.
		into := make([]int32, len(charts))
		for i := range into {
			into[i] = -1
		}
		type guest struct {
			chart  int32
			shared float64
		}
		guests := make([][]guest, len(charts))
		type border struct {
			chart     int32
			all, soft float64
		}
		for _, c := range order {
			if stuck[c] || len(guests[c]) > 0 {
				continue
			}
			var borders []border
			outline := 0.0
			for _, t := range charts[c].Faces {
				for k := range int32(3) {
					h := 3*t + k
					if s.opp[h] >= 0 {
						continue
					}
					d := sub3(s.pos[s.end(h)], s.pos[s.start(h)])
					length := math.Sqrt(dot3(d, d))
					outline += length
					o := s.near[h]
					if o < 0 || in[o/3] == c {
						continue
					}
					i := slices.IndexFunc(borders, func(b border) bool { return b.chart == in[o/3] })
					if i < 0 {
						i = len(borders)
						borders = append(borders, border{chart: in[o/3]})
					}
					borders[i].all += length
					if !s.crease[h] {
						borders[i].soft += length
					}
				}
			}
			best, longest := int32(-1), 0.0
			for _, b := range borders {
				shared := 0.0
				switch {
				case into[b.chart] >= 0:
				case area[c] <= crumbShare*area[b.chart]:
					shared = b.all
				case area[c] <= area[b.chart]:
					shared = b.soft
				}
				if shared > longest || shared == longest && shared > 0 && b.chart < best {
					best, longest = b.chart, shared
				}
			}
			if best >= 0 {
				into[c] = best
				guests[best] = append(guests[best], guest{c, longest / outline})
			}
		}
		var hosts []int32
		for i := range guests {
			if len(guests[i]) > 0 {
				hosts = append(hosts, int32(i))
				slices.SortStableFunc(guests[i], func(a, b guest) int { return cmp.Compare(b.shared, a.shared) })
			}
		}
		if len(hosts) == 0 {
			break
		}
		gone := make([]bool, len(charts))
		Parallel(len(hosts), func(i int) {
			host := hosts[i]
			for list := guests[host]; len(list) > 0; list = list[:len(list)/2] {
				faces := slices.Clone(charts[host].Faces)
				var linked []int32
				for _, g := range list {
					crumb := area[g.chart] <= crumbShare*area[host]
					for _, t := range charts[g.chart].Faces {
						for k := range int32(3) {
							h := 3*t + k
							if o := s.near[h]; s.opp[h] < 0 && o >= 0 && in[o/3] == host && (crumb || !s.crease[h]) {
								s.opp[h], s.opp[o] = o, h
								linked = append(linked, h)
							}
						}
					}
					faces = append(faces, charts[g.chart].Faces...)
				}
				slices.Sort(faces)
				if c, ok := s.layOut(faces, limit, false); ok {
					charts[host] = c
					for _, g := range list {
						gone[g.chart] = true
					}
					return
				}
				for _, h := range linked {
					s.sever(h)
				}
				if len(list) == 1 {
					stuck[list[0].chart] = true
				}
			}
		})
		kept := charts[:0]
		still := stuck[:0]
		for i, c := range charts {
			if !gone[i] {
				kept = append(kept, c)
				still = append(still, stuck[i])
			}
		}
		charts, stuck = kept, still
	}
	return charts
}

// layOut lays faces out as one chart after cutting them open into a disk, and reports whether its stretch is within limit and it is whole and clear. When it is not, the cuts are taken back. hard is whether to keep a chart from lying over itself that would.
func (s *Surface) layOut(faces []int32, limit float64, hard bool) (Chart, bool) {
	kept := make([]int32, 0, 3*len(faces))
	for _, t := range faces {
		kept = append(kept, s.opp[3*t], s.opp[3*t+1], s.opp[3*t+2])
	}
	p := s.open(faces)
	c := p.layOut(limit, hard)
	if c.Whole && c.Clear && c.Stretch <= limit {
		return c, true
	}
	for i, t := range faces {
		copy(s.opp[3*t:3*t+3], kept[3*i:3*i+3])
	}
	return c, false
}

// layOut lays the patch out with as little stretch as it can, or until it is clear that more than limit remains.
func (p *patch) layOut(limit float64, hard bool) Chart {
	rests := make([]Rest, len(p.tris))
	for t, tri := range p.tris {
		rests[t] = RestOf(p.pos[tri[0]], p.pos[tri[1]], p.pos[tri[2]])
	}
	c := Chart{Faces: p.faces, Tris: p.tris}
	c.UV, c.Whole = Start(p.pos, p.tris, rests, p.loops)
	if !c.Whole {
		return c
	}
	hard = hard && len(p.loops) == 1
	var before [][2]float64 // the last UVs before the chart came to lie over itself
	within := hard && !Overlaps(c.UV, p.loops)
	if within {
		before = slices.Clone(c.UV)
	}
	problem := New(len(p.pos), p.tris, rests, nil)
	last := math.Inf(1)
	problem.Minimize(c.UV, maxSteps, func(step int, uv [][2]float64) bool {
		now := problem.Stretch(uv)
		going := now <= limit || step < 2 || last-now > giveUp*(now-limit)
		last = now
		if within = within && !Overlaps(uv, p.loops); within {
			copy(before, uv)
		}
		return going
	})
	c.Stretch = problem.Stretch(c.UV)
	hits := crossings(c.UV, p.loops, mostCrossings)
	c.Clear = len(hits) == 0 && (len(p.loops) == 1 || !wound(c.UV, p.loops))
	if c.Clear || len(hits) == 0 {
		return c
	}
	if hard && c.Stretch <= limit && len(hits) < mostCrossings {
		if before == nil {
			before = InCircle(p.pos, p.tris, p.loops[0], problem.Area())
		}
		stretch := MinimizeApart(before, p.tris, rests, p.loops, nil, apartSteps, int(mostHeld*float64(len(p.loops[0])))+8, func(step int, last, now float64) bool {
			if now <= limit {
				return last-now >= 0.02*(now-1)
			}
			return step <= 3 || last-now >= giveUp/3*(now-limit)
		})
		if stretch <= limit {
			c.UV, c.Stretch, c.Clear = before, stretch, true
			return c
		}
	}
	// The boundary's sides by the vertex they start from.
	next, of := make([]int32, len(p.pos)), make([]int32, len(p.pos))
	for _, l := range p.loops {
		for i, v := range l {
			next[v] = l[(i+1)%len(l)] + 1
		}
	}
	for t, tri := range p.tris {
		for k, v := range tri {
			if next[v] == tri[(k+1)%3]+1 {
				of[v] = int32(t)
			}
		}
	}
	for _, h := range hits {
		if a, b := of[h[0]], of[h[2]]; a != b {
			c.clash = append(c.clash, [2]int32{a, b})
		}
	}
	return c
}

// InCircle lays the disk tris out in a circle of the given area, its boundary by its lengths at pos.
func InCircle(pos [][3]float64, tris [][3]int32, loop []int32, area float64) [][2]float64 {
	return Circle(len(pos), tris, loop, func(a, b int32) float64 {
		d := sub3(pos[b], pos[a])
		return math.Sqrt(dot3(d, d))
	}, area)
}

// Start lays tris, whose shapes are rests, out without turning any over, at their true area: conformally where that turns none over, otherwise in a circle. It reports false when neither does.
func Start(pos [][3]float64, tris [][3]int32, rests []Rest, loops [][]int32) ([][2]float64, bool) {
	area := 0.0
	for _, r := range rests {
		area += r.area()
	}
	list := make([]int32, 0, len(pos))
	for _, l := range loops {
		list = append(list, l...)
	}
	if len(loops) == 0 {
		for v := range pos {
			list = append(list, int32(v))
		}
	}
	var uv [][2]float64
	if a, b := farPair(pos, list); a != b {
		uv = Conformal(len(pos), tris, rests, a, b)
		size := 0.0
		for _, t := range tris {
			a, b, c := uv[t[0]], uv[t[1]], uv[t[2]]
			size += ((b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])) / 2
		}
		if size > 0 && !math.IsInf(size, 0) {
			f := math.Sqrt(area / size)
			for v := range uv {
				uv[v] = [2]float64{uv[v][0] * f, uv[v][1] * f}
			}
			if Whole(tris, uv) {
				return uv, true
			}
		}
	}
	if len(loops) != 1 || len(loops[0]) < 3 {
		return uv, false
	}
	uv = InCircle(pos, tris, loops[0], area)
	return uv, Whole(tris, uv)
}

// halve cuts faces, which hang together, into two or more sets that do, with the triangles of each clash in different ones where that costs little.
func (s *Surface) halve(faces []int32, clash [][2]int32) [][]int32 {
	p := s.patch(faces)
	l := s.links(p)
	first, _ := l.paths([]int32{0})
	seeds := []int32{farthest(first)}
	if len(clash) > 0 {
		for _, c := range [2][2]int32{clash[0], clash[len(clash)/2]} {
			seeds = append(seeds, p.tris[c[0]][0], p.tris[c[1]][0])
		}
	}
	most := len(seeds) + sweepSeeds - 1
	against := make([][]int32, len(faces))
	for _, c := range clash {
		against[c[0]] = append(against[c[0]], c[1])
		against[c[1]] = append(against[c[1]], c[0])
	}
	near := make([]float64, len(p.pos))
	for i := range near {
		near[i] = math.Inf(1)
	}
	total := 0.0
	for _, t := range faces {
		total += s.area[t]
	}
	type cut struct {
		score float64
		order []int32
		upTo  int
	}
	best := cut{score: math.Inf(1)}
	for i := 0; i < len(seeds); i++ {
		d, _ := l.paths(seeds[i : i+1])
		for v := range near {
			near[v] = min(near[v], d[v])
		}
		if next := farthest(near); len(seeds) < most && near[next] > 0 {
			seeds = append(seeds, next)
		}
		if score, order, upTo := s.sweep(p, d, total, against, len(clash)); score < best.score {
			best = cut{score, order, upTo}
		}
	}
	side := make([]bool, len(faces))
	if best.order == nil {
		// A few large faces leave no even cut: the first is split from the rest.
		side[0] = true
	}
	for _, i := range best.order[:best.upTo] {
		side[i] = true
	}
	s.straighten(p, side)
	for i, t := range faces {
		for k := range int32(3) {
			if o := s.opp[3*t+k]; o >= 0 && side[i] != side[s.at[o/3]] {
				s.sever(3*t + k)
			}
		}
	}
	return s.Pieces(faces)
}

// sweep takes the faces of p in the order of their distance d and finds after which of them the cost of the seam around those taken is least for the area it separates. against lists for each face those it clashes with, clashes of them in all, and as many as a cut leaves together make it dearer.
func (s *Surface) sweep(p *patch, d []float64, total float64, against [][]int32, clashes int) (float64, []int32, int) {
	n := len(p.faces)
	order := make([]int32, n)
	at := make([]float64, n)
	for i, t := range p.tris {
		order[i] = int32(i)
		at[i] = d[t[0]] + d[t[1]] + d[t[2]]
	}
	slices.SortFunc(order, func(a, b int32) int { return cmp.Or(cmp.Compare(at[a], at[b]), int(a-b)) })
	taken := make([]bool, n)
	best, upTo := math.Inf(1), 0
	seam, area := 0.0, 0.0
	together := clashes
	for i, f := range order {
		taken[f] = true
		t := p.faces[f]
		area += s.area[t]
		for k := range int32(3) {
			h := 3*t + k
			if o := s.opp[h]; o >= 0 {
				if c := s.cost(h); taken[s.at[o/3]] {
					seam -= c
				} else {
					seam += c
				}
			}
		}
		for _, o := range against[f] {
			if taken[o] {
				together++
			} else {
				together--
			}
		}
		small := min(area, total-area)
		if small < leastShare*total || i == n-1 {
			continue
		}
		if score := max(seam, 0) / math.Sqrt(small) * (1 + clashCost*float64(together)/float64(max(clashes, 1))); score < best {
			best, upTo = score, i+1
		}
	}
	if upTo == 0 {
		return best, nil, 0
	}
	return best, order, upTo
}

// straighten moves faces along the line between the two sides over it where that makes it shorter, and gives small islands of one side in the other to that.
func (s *Surface) straighten(p *patch, side []bool) {
	for range 20 {
		moved := false
		for i, t := range p.faces {
			same, other := 0.0, 0.0
			for k := range int32(3) {
				h := 3*t + k
				if o := s.opp[h]; o >= 0 {
					if side[s.at[o/3]] == side[i] {
						same += s.cost(h)
					} else {
						other += s.cost(h)
					}
				}
			}
			if other > same*(1+1e-9) && same > 0 {
				side[i] = !side[i]
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	total := 0.0
	for _, t := range p.faces {
		total += s.area[t]
	}
	seen := make([]bool, len(side))
	for i := range side {
		if seen[i] {
			continue
		}
		seen[i] = true
		set := []int32{int32(i)}
		area := 0.0
		for j := 0; j < len(set); j++ {
			t := p.faces[set[j]]
			area += s.area[t]
			for k := range int32(3) {
				if o := s.opp[3*t+k]; o >= 0 {
					if g := s.at[o/3]; !seen[g] && side[g] == side[i] {
						seen[g] = true
						set = append(set, g)
					}
				}
			}
		}
		if area < leastShare/2*total && len(set) < len(side) {
			for _, f := range set {
				side[f] = !side[f]
			}
		}
	}
	for _, x := range side[1:] {
		if x != side[0] {
			return
		}
	}
	side[0] = !side[0]
}

// Parallel calls f for each of n, on as many processors as there are.
func Parallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}
