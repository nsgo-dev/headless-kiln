package hairguide

import (
	"cmp"
	"math"
	"slices"
)

const (
	// spread is how far apart guides lie round the head, and stride how long their segments are, in metres on a 1.6 m figure.
	spread = 0.085
	stride = 0.095
	// MostGuides and MostSegments bound the joints the hair adds, so a figure with fingers and a skirt stays under 128; the tip of a guide is a joint too.
	MostGuides   = 7
	MostSegments = 5
	// parting is the angle without hair that sets two strands apart, such as two pigtails.
	parting = math.Pi / 6
)

// Guide is a line down the middle of a share of the hair, from where it leaves the skull to its tip, its points evenly spaced along the hair.
type Guide struct {
	Points []Vec
	// Thick is how far the hair reaches from each point toward the body.
	Thick []float64
	// Angle is where round the head the guide hangs, 0 in front and positive to the figure's left, and Strand which strand of hair it is in: neighbours in one strand hold together.
	Angle  float64
	Strand int
	// seg is the length of hair to a segment.
	seg float64
}

// Influence is one joint's hold on a vertex: joint Joint of guide Guide, or the head where Guide is -1.
type Influence struct {
	Guide, Joint int
	Weight       float64
}

// Layout is the guides laid down a figure's hair and what each vertex of the hair follows.
type Layout struct {
	Guides []Guide
	// Verts are the hair's vertices and Influences what each follows, at most four, weights adding up to 1.
	Verts      []int32
	Influences [][]Influence
}

// turn is the angle from b to a, in (-π, π].
func turn(a, b float64) float64 { return math.Remainder(a-b, 2*math.Pi) }

// Lay lays guides down hair h of m: at most most of them, each of at most segments segments, side by side in every strand, so the hair bends as one sheet where it is one and a pigtail swings by itself.
func Lay(m Mesh, h *Hair, sk Skull, most, segments int) *Layout {
	n := len(h.Verts)
	at, scale := sk.Pivot, sk.scale()
	pos, angle, out := make([]Vec, n), make([]float64, n), make([]float64, n)
	for i, v := range h.Verts {
		p := m.Pos[v]
		pos[i] = p
		angle[i], out[i] = math.Atan2(p[0]-at[0], p[2]-at[2]), math.Hypot(p[0]-at[0], p[2]-at[2])
	}
	free := 0.35 * percentile(h.down, nil, 0.98)
	// Where round the head the free lengths hang, in steps of 5 degrees.
	const steps = 72
	var count [steps]int
	total := 0
	for i := range n {
		if h.down[i] > free {
			count[int((angle[i]/(2*math.Pi)+1)*steps)%steps]++
			total++
		}
	}
	// strand is an arc of the head's circle hair hangs from, without a parting.
	type strand struct{ from, span float64 }
	var strands []strand
	full := func(i int) bool { c := count[i%steps]; return c > 0 && 1000*c > total }
	gap := int(math.Round(parting / (2 * math.Pi) * steps))
	start := -1
	for i := range steps {
		bare := true
		for d := 1; d <= gap; d++ {
			bare = bare && !full(i+steps-d)
		}
		if full(i) && bare {
			start = i
			break
		}
	}
	if start < 0 {
		strands = []strand{{0, 2 * math.Pi}}
	} else {
		from, last := start, start
		for i := start + 1; i <= start+steps; i++ {
			if i == start+steps || full(i) && i-last > gap {
				strands = append(strands, strand{float64(from) * 2 * math.Pi / steps, float64(last-from+1) * 2 * math.Pi / steps})
				from = i
			}
			if full(i) {
				last = i
			}
		}
	}
	// Vertices outside every strand's arc, such as roots, go to the nearest.
	of := make([]int, n)
	reach, held := make([]float64, len(strands)), make([]float64, len(strands))
	for i := range n {
		best := math.Inf(1)
		for s, st := range strands {
			if d := max(math.Abs(turn(angle[i], st.from+st.span/2))-st.span/2, 0); d < best {
				best, of[i] = d, s
			}
		}
		if h.down[i] > free {
			reach[of[i]] += out[i]
			held[of[i]]++
		}
	}
	want, sum := make([]float64, len(strands)), 0.0
	for s, st := range strands {
		want[s] = max(1, st.span*reach[s]/max(held[s], 1)/(spread*scale))
		sum += want[s]
	}
	l := &Layout{Verts: h.Verts}
	first, number := make([]int, len(strands)), make([]int, len(strands))
	for s, st := range strands {
		first[s], number[s] = len(l.Guides), max(1, int(math.Round(want[s]*min(1, float64(most)/sum))))
		for i := range number[s] {
			l.Guides = append(l.Guides, Guide{Angle: turn(st.from+(float64(i)+0.5)*st.span/float64(number[s]), 0), Strand: s})
		}
	}
	// share is what part of each vertex follows the guide left and what part the next one.
	left, share := make([]int, n), make([]float64, n)
	for i := range n {
		st, k := strands[of[i]], number[of[i]]
		x := clamp((turn(angle[i], st.from+st.span/2)+st.span/2)/st.span*float64(k)-0.5, 0, float64(k-1))
		j := min(int(x), max(k-2, 0))
		left[i], share[i] = first[of[i]]+j, x-float64(j)
	}
	on := func(i, g int) float64 {
		switch {
		case left[i] == g:
			return 1 - share[i]
		case left[i]+1 == g:
			return share[i]
		}
		return 0
	}
	// edges are the hair's edges that lead down, by the places of their ends in h.Verts.
	place := make(map[int32]int, n)
	for i, v := range h.Verts {
		place[v] = i
	}
	var edges [][2]int
	for _, t := range m.Tris {
		for k := range 3 {
			a, okA := place[t[k]]
			b, okB := place[t[(k+1)%3]]
			if okA && okB && h.down[a] != h.down[b] {
				if h.down[a] > h.down[b] {
					a, b = b, a
				}
				edges = append(edges, [2]int{a, b})
			}
		}
	}
	kept := l.Guides[:0]
	for g := range l.Guides {
		gd := l.Guides[g]
		length := percentile(h.down, func(i int) bool { return on(i, g) > 0.3 }, 0.96)
		k := int(clamp(math.Round(length/(stride*scale)), 2, float64(segments)))
		gd.seg = max(length/float64(k), 1e-4)
		for q := range k + 1 {
			// The middle of where the hair's edges cross about this far down, so the line is as good on locks of a few long faces as on fine ones.
			levels := []float64{float64(q) - 0.4, float64(q) - 0.2, float64(q), float64(q) + 0.2, float64(q) + 0.4}
			if q == 0 {
				levels = []float64{0.05, 0.1}
			}
			var p Vec
			w := 0.0
			for _, e := range edges {
				a, b := e[0], e[1]
				for _, at := range levels {
					at *= gd.seg
					if h.down[a] >= at || h.down[b] < at {
						continue
					}
					f := (at - h.down[a]) / (h.down[b] - h.down[a])
					x := on(a, g) + float64((on(b, g)-on(a, g))*f)
					p, w = p.plus(pos[a].add(pos[b].sub(pos[a]).scale(f)), x), w+x
				}
			}
			if w <= 0 && q > 0 {
				p, w = gd.Points[q-1].plus(Vec{0, -1, 0}, gd.seg), 1
			}
			gd.Points = append(gd.Points, p.scale(1/max(w, 1e-30)))
		}
		kept = append(kept, gd)
	}
	l.Guides = kept
	l.Influences = make([][]Influence, n)
	for i := range n {
		var in []Influence
		add := func(g, j int, w float64) {
			if w <= 0 {
				return
			}
			for k := range in {
				if in[k].Guide == g && in[k].Joint == j {
					in[k].Weight += w
					return
				}
			}
			in = append(in, Influence{g, j, w})
		}
		for _, g := range []int{left[i], left[i] + 1} {
			w := 0.0
			if g < len(l.Guides) {
				w = on(i, g)
			}
			if w <= 0 {
				continue
			}
			gd := &l.Guides[g]
			t := h.down[i] / gd.seg
			held := ease(0, 0.7, t)
			add(-1, 0, w*(1-held))
			last := len(gd.Points) - 2
			t = clamp(t-0.5, 0, float64(last))
			j := min(int(t), last)
			f := ease(0, 1, t-float64(j))
			add(g, j, w*held*(1-f))
			add(g, j+1, w*held*f)
		}
		slices.SortStableFunc(in, func(a, b Influence) int { return cmp.Compare(b.Weight, a.Weight) })
		in = in[:min(len(in), 4)]
		sum := 0.0
		for _, x := range in {
			sum += x.Weight
		}
		for k := range in {
			in[k].Weight /= sum
		}
		l.Influences[i] = in
	}
	return l
}

// Thicken measures how far the hair reaches from every guide toward the body, whose capsules are caps.
func (l *Layout) Thicken(m Mesh, h *Hair, sk Skull, caps []Capsule) {
	for g := range l.Guides {
		gd := &l.Guides[g]
		gd.Thick = make([]float64, len(gd.Points))
		for k, p := range gd.Points {
			best, to := math.Inf(1), Vec{}
			for _, c := range caps {
				if limb(c.Bone) {
					continue
				}
				q := closest(c.A, c.B, p)
				if d := p.sub(q).len() - c.Radius; d < best {
					best, to = d, q
				}
			}
			if math.IsInf(best, 1) {
				continue
			}
			in := to.sub(p).dir()
			var off []float64
			for i, v := range l.Verts {
				if math.Abs(h.down[i]-float64(k)*gd.seg) > 0.5*gd.seg {
					continue
				}
				w := 0.0
				for _, x := range l.Influences[i] {
					if x.Guide == g {
						w += x.Weight
					}
				}
				if w > 0.5 {
					off = append(off, m.Pos[v].sub(p).dot(in))
				}
			}
			if len(off) > 0 {
				gd.Thick[k] = clamp(percentile(off, nil, 0.85), 0, min(0.05*sk.scale(), max(best, 0)))
			}
		}
	}
}

// percentile is the value q of the way up those of xs that take, all where it is nil, 0 for none.
func percentile(xs []float64, take func(i int) bool, q float64) float64 {
	var s []float64
	for i, x := range xs {
		if take == nil || take(i) {
			s = append(s, x)
		}
	}
	if len(s) == 0 {
		return 0
	}
	slices.Sort(s)
	return s[int(math.Round(q*float64(len(s)-1)))]
}
