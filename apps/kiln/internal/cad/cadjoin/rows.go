package cadjoin

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// job is one face to lay heads on, or what is laid already.
type job struct {
	f    *face
	h    heading
	at   []cadcore.Vec2
	done []Joint
}

// board is a job on a board: along is the way it runs, in space and in the frame of its face, and across the other.
type board struct {
	*job
	dir           cadcore.Vec3
	along, across cadcore.Vec2
	mid           cadcore.Vec2
	long, wide    float64
}

// boards are the boards among the jobs that are as free as a carpenter is in where their nails go.
func boards(jobs []job) []board {
	var out []board
	for i := range jobs {
		g := &jobs[i]
		if g.f == nil || g.h.count > 0 || g.h.kind != Nail && g.h.kind != Peg && g.h.kind != Screw || g.f.j.parts[g.f.plate].Stuff != Wood {
			continue
		}
		ext := g.f.held.hi.Sub(g.f.held.lo)
		b := board{job: g, dir: g.f.u, along: cadcore.Vec2{X: 1}, across: cadcore.Vec2{Y: 1}, mid: g.f.held.lo.Add(g.f.held.hi).Scale(.5), long: ext.X, wide: ext.Y}
		if ext.Y > ext.X {
			b.dir, b.along, b.across, b.long, b.wide = g.f.v, b.across, b.along, b.wide, b.long
		}
		if b.long > 2.2*b.wide {
			out = append(out, b)
		}
	}
	return out
}

// align gives the boards that lie side by side on one part common lines for their nails, as over the posts of a frame behind them, and on each board the same share of its width.
func (j *joiner) align(jobs []job) {
	all := boards(jobs)
	taken := make([]bool, len(all))
	for i, a := range all {
		if taken[i] {
			continue
		}
		group := []board{a}
		mid := a.f.solid(a.mid)
		for k := i + 1; k < len(all); k++ {
			b := all[k]
			if !taken[k] && b.f.base == a.f.base && b.h.kind == a.h.kind && b.f.n.Dot(a.f.n) > .999 && math.Abs(b.dir.Dot(a.dir)) > .999 && math.Abs(b.f.solid(b.mid).Sub(mid).Dot(a.f.n)) < .6*min(a.f.thick, b.f.thick) {
				taken[k] = true
				group = append(group, b)
			}
		}
		if len(group) < 2 {
			continue
		}
		lo, hi, d := math.Inf(1), math.Inf(-1), math.Inf(1)
		for _, b := range group {
			s := b.f.solid(b.mid).Dot(a.dir)
			lo, hi, d = min(lo, s-b.long/2), max(hi, s+b.long/2), min(d, b.h.size)
		}
		in := min(max(1.3*d, min(.1*(hi-lo), 2.5*d)), (hi-lo)/2)
		lo, hi = lo+in, hi-in
		n := min(max(int(math.Round((hi-lo)/a.h.pitch)), 1), 8)
		for _, b := range group {
			b.h.size, b.f.line = d, i+1
			b.at = []cadcore.Vec2{}
		}
		for k := range n + 1 {
			t := lo + (hi-lo)*float64(k)/float64(n)
			line, free, all := make([][]cadcore.Vec2, len(group)), 0, 0
			for m, b := range group {
				s := t - b.f.solid(b.mid).Dot(a.dir)
				if math.Abs(s) > b.long/2-.8*d {
					continue
				}
				off := .27 * b.wide
				if b.wide < 3.6*d {
					off = 0
				}
				for side := -1.0; side <= 1; side += 2 {
					// A hand does not hit the line to a hair.
					slip := .1 * d * (unit("line", b.f.plate, 2*k+int(side)) - .5)
					q := b.mid.Add(b.along.Scale(s/b.dir.Dot(a.dir) + slip)).Add(b.across.Scale(side * off))
					all++
					if _, ok := b.f.on(q); ok {
						line[m] = append(line[m], q)
						free++
					}
					if off == 0 {
						break
					}
				}
			}
			if 2*free < all && k > 0 && k < n {
				// Most of it is behind something, and what is left would look lost.
				continue
			}
			for m, b := range group {
				b.at = append(b.at, line[m]...)
			}
		}
	}
}

// row lays heads along the edges of part i, as the tacks of a leather edge or the rivets of a rim.
func (j *joiner) row(i int) []Joint {
	p, want := &j.parts[i], j.parts[i].Want
	kind, like := want.Kind, -1
	if kind == "" || kind.round() {
		if kind = Nail; p.Stuff.metal() {
			kind = Rivet
		}
	}
	if p.Stuff.metal() || kind == Peg {
		like = i
	}
	look := kind
	if kind == Nail || kind == Rivet {
		look = stud
	}
	out := cadcore.NewPolyMesh()
	heads := 0
	var feet [][2]cadcore.Vec3
	row := &face{}
	scale := j.scale(i)
	for _, o := range p.Edges {
		size := want.Size
		if size == 0 {
			size = max(min(.025*math.Sqrt(o.Area), .45*o.Wide, mostHead*scale), seenHead*scale)
		}
		if size > .9*o.Wide {
			continue
		}
		gap := want.Gap
		if gap == 0 {
			gap = 3 * size
		}
		for _, s := range o.Seats(size, gap) {
			if j.hidden(i, s.A, s.B) || j.crowded(s.A, size/2, row) {
				continue
			}
			out.Merge(stand(headMesh(look, size/2, .25*size, 0, len(j.heads)), s.A, s.B))
			j.heads = append(j.heads, taken{s.A, size / 2, row})
			feet = append(feet, [2]cadcore.Vec3{s.A, s.B})
			heads++
		}
	}
	if heads == 0 {
		return nil
	}
	return []Joint{{A: i, B: i, Kind: kind, Heads: heads, Mesh: out, Feet: feet, Like: like}}
}

// hidden reports whether another part lies over p, a place on part i that faces n, or around it.
func (j *joiner) hidden(i int, p, n cadcore.Vec3) bool {
	room := clearOf * j.scale(i)
	over := cadcore.EmptyBBox()
	over.Expand(p)
	over.Expand(p.Add(n.Scale(room)))
	for k := range j.parts {
		if k == i || !cadcore.BoxesOverlap(j.boxes[k], over, 0) {
			continue
		}
		// A ray that leaves the part began inside it.
		if h := j.tree(k).Raycast(p, n, 0, 2*j.diag); h.Hit && (h.Normal.Dot(n) > 0 || h.Dist < room) {
			return true
		}
	}
	return false
}
