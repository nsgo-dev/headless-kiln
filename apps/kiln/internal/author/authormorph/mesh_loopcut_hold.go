package authormorph

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
)

// lcHoldRing is one edge ring with its rungs oriented so the pa ends run along one rail chain and the pb ends along the other.
type lcHoldRing struct {
	rungs  [][2]uint32
	quads  []lcRingQuad
	closed bool
	// sharpA and sharpB report whether any quad's rail on the pa or pb side is sharp.
	sharpA, sharpB bool
}

// sharpEdges returns the position edges that hold loops: manifold edges past the dihedral angle and, with seams, UV seams, the edges between two parts and open or non-manifold edges.
func (p *lcPart) sharpEdges(angleDeg float64, seams bool) map[[2]uint32]bool {
	type ref struct{ tri, k int }
	refs := make(map[[2]uint32][]ref, len(p.sm.Tris)*3/2)
	var keys [][2]uint32
	for ti, t := range p.sm.Tris {
		for k := range 3 {
			a, b := p.posID[t[k]], p.posID[t[(k+1)%3]]
			if a == b {
				continue
			}
			e := authormeshchair.U32EdgeKey(a, b)
			if _, ok := refs[e]; !ok {
				keys = append(keys, e)
			}
			refs[e] = append(refs[e], ref{ti, k})
		}
	}
	cosThresh := math.Cos(angleDeg * math.Pi / 180)
	sharp := make(map[[2]uint32]bool)
	for _, e := range keys {
		rs := refs[e]
		if len(rs) != 2 {
			if seams {
				sharp[e] = true
			}
			continue
		}
		t0, t1 := p.sm.Tris[rs[0].tri], p.sm.Tris[rs[1].tri]
		n0, a0 := authormeshchair.TriNormal64(p.sm.Positions[t0[0]], p.sm.Positions[t0[1]], p.sm.Positions[t0[2]])
		n1, a1 := authormeshchair.TriNormal64(p.sm.Positions[t1[0]], p.sm.Positions[t1[1]], p.sm.Positions[t1[2]])
		if a0 > 0 && a1 > 0 && authormeshchair.Dot64(n0, n1) < cosThresh {
			sharp[e] = true
			continue
		}
		if seams && len(p.sm.Parts) > 0 && p.sm.Parts[t0[0]] != p.sm.Parts[t1[0]] {
			sharp[e] = true
			continue
		}
		if seams && len(p.sm.Uvs) > 0 {
			// The second triangle runs the edge the other way, so its end vertex pairs with the first one's start.
			u0, v0 := t0[rs[0].k], t0[(rs[0].k+1)%3]
			u1, v1 := t1[(rs[1].k+1)%3], t1[rs[1].k]
			if p.posID[u0] != p.posID[u1] {
				u1, v1 = v1, u1
			}
			if p.sm.Uvs[u0] != p.sm.Uvs[u1] || p.sm.Uvs[v0] != p.sm.Uvs[v1] {
				sharp[e] = true
			}
		}
	}
	return sharp
}

// holdRings walks every edge ring of the part's quads once per crossing direction, so a quad can belong to two rings.
func (p *lcPart) holdRings(sharp map[[2]uint32]bool) []lcHoldRing {
	inRing := make(map[[2]uint32]bool)
	claimed := make(map[int]bool)
	var rings []lcHoldRing
	for _, s := range p.sides {
		if inRing[s] {
			continue
		}
		var faces []int
		if refs := p.edgeFaces[s]; len(refs) <= 2 {
			for _, r := range refs {
				if r.quad >= 0 {
					faces = append(faces, r.quad)
				}
			}
		}
		if len(faces) == 0 {
			continue
		}
		r := lcHoldRing{}
		inRing[s] = true
		// walk crosses quads from (pa, pb), appending rungs in walking order, and reports whether it came back to s.
		walk := func(pa, pb uint32, face int, front bool) bool {
			var rungs [][2]uint32
			defer func() {
				if front {
					for i, j := 0, len(rungs)-1; i < j; i, j = i+1, j-1 {
						rungs[i], rungs[j] = rungs[j], rungs[i]
					}
					r.rungs = append(rungs, r.rungs...)
				} else {
					r.rungs = append(r.rungs, rungs...)
				}
			}()
			for {
				q := p.quads[face]
				side := -1
				for k := range 4 {
					if authormeshchair.U32EdgeKey(q.Pids[k], q.Pids[(k+1)%4]) == authormeshchair.U32EdgeKey(pa, pb) {
						side = k
						break
					}
				}
				if side < 0 || claimed[face*2+side%2] {
					return false
				}
				claimed[face*2+side%2] = true
				r.quads = append(r.quads, lcRingQuad{quad: face, side: side})
				var na, nb uint32
				if q.Pids[side] == pa {
					na, nb = q.Pids[(side+3)%4], q.Pids[(side+2)%4]
				} else {
					na, nb = q.Pids[(side+2)%4], q.Pids[(side+3)%4]
				}
				r.sharpA = r.sharpA || sharp[authormeshchair.U32EdgeKey(pa, na)]
				r.sharpB = r.sharpB || sharp[authormeshchair.U32EdgeKey(pb, nb)]
				k := authormeshchair.U32EdgeKey(na, nb)
				if k == s {
					return true
				}
				if inRing[k] {
					return false
				}
				inRing[k] = true
				rungs = append(rungs, [2]uint32{na, nb})
				refs := p.edgeFaces[k]
				if len(refs) != 2 {
					return false
				}
				next := refs[0]
				if next.quad == face {
					next = refs[1]
				}
				if next.quad < 0 || next.quad == face {
					return false
				}
				pa, pb, face = na, nb, next.quad
			}
		}
		r.rungs = [][2]uint32{s}
		if walk(s[0], s[1], faces[0], false) {
			r.closed = true
		} else if len(faces) > 1 {
			walk(s[0], s[1], faces[1], true)
		}
		rings = append(rings, r)
	}
	return rings
}

// holdLoops inserts holding loops Offset world units from every sharp rail and rebuilds the part, crossing loops meeting in quad grids.
func (p *lcPart) holdLoops(opts LoopCutOptions) (rings, closed, edgesCut, sharpCount, clamped int) {
	sharp := p.sharpEdges(opts.SharpAngleDeg, opts.Seams)
	sharpCount = len(sharp)
	cutEdges := make(map[[2]uint32]*lcCutEdge)
	var order [][2]uint32
	var ringQuads []lcRingQuad
	for _, r := range p.holdRings(sharp) {
		if !r.sharpA && !r.sharpB {
			continue
		}
		rings++
		if r.closed {
			closed++
		}
		ringQuads = append(ringQuads, r.quads...)
		// Two loops must stay ordered and apart, one loop must stay inside its rung.
		limit := 0.5
		if r.sharpA && r.sharpB {
			limit = 1.0 / 3
		}
		for _, rung := range r.rungs {
			a, b := p.world[rung[0]], p.world[rung[1]]
			d := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
			f := limit
			if l := math.Sqrt(authormeshchair.Dot64(d, d)); l > 0 && opts.Offset/l <= limit {
				f = opts.Offset / l
			} else {
				clamped++
			}
			var ts []float64
			if r.sharpA {
				ts = append(ts, f)
			}
			if r.sharpB {
				ts = append(ts, 1-f)
			}
			k := authormeshchair.U32EdgeKey(rung[0], rung[1])
			cutEdges[k] = &lcCutEdge{pa: rung[0], pb: rung[1], t: ts}
			order = append(order, k)
		}
	}
	if rings == 0 {
		return 0, 0, 0, sharpCount, 0
	}
	p.placePositions(cutEdges, order, opts.Smoothness)
	p.rebuild(cutEdges, ringQuads, true)
	return rings, closed, len(order), sharpCount, clamped
}
