package blendgen

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// This file evaluates the Bevel modifier's Custom profile as Blender 5.2 does, every rule found by beveling prisms, rotated boxes, chains of edges round boxes and spheres and flat grids in Blender through its Python API, sampling CurveProfile.initialize for random profiles, and reading the CurveProfile structs Blender writes to its files; no Blender code was read.
//
// A .blend keeps only a CurveProfile's control points (its path), each with the types of its two handles and the stored places of its free and aligned ones; Blender rebuilds the rest, the automatic and vector handles and the sampled points, from them, and so does kiln.

// Handle types of a CurveProfilePoint.
const (
	profileFree   = 0
	profileAuto   = 1
	profileVector = 2
	profileAlign  = 3
)

// CurveProfile flags.
const (
	profileSampleStraight = 4
	profileSampleEven     = 8
)

// profileAutoHandle is an automatic handle's length over its neighbouring chord, fitted on 40 profiles to 8e-7.
const profileAutoHandle = 1 / 2.5614

// profileTablePerEdge is how many points per segment of its path the curve's table, which even-length sampling spaces its points along, holds.
const profileTablePerEdge = 16

// profileFlat is how close, in degrees, to a straight line a profile's ends and corner may lie for Blender to ignore the profile and space its points evenly between its ends: a fold of 1.995 degrees did, one of 2 did not, whatever the width.
const profileFlat = 2.0

// ProfilePoint is a control point of a CurveProfile, at (X, Y), (1, 0) being a profile's start and (0, 1) its end, with the types of its handles before and after it (0 free, 1 automatic, 2 vector, 3 aligned) and the stored places of those handles.
type ProfilePoint struct {
	X, Y         float64
	H1, H2       int
	H1Loc, H2Loc [2]float64
}

// CurveProfile is the Bevel modifier's custom profile, its control points from (1, 0) to (0, 1) and its flags: 4 samples straight segments like curved ones, 8 spaces the points by length.
type CurveProfile struct {
	Points []ProfilePoint
	Flag   int
}

// readCurveProfile reads the CurveProfile v.
func readCurveProfile(v blend.Value) (*CurveProfile, error) {
	if !v.Valid() {
		return nil, errors.New("bevel: the custom profile is missing")
	}
	pts := v.Elems("path")
	pts = pts[:max(0, min(int(v.Int("path_len")), len(pts)))]
	if len(pts) < 2 {
		return nil, fmt.Errorf("bevel: a custom profile of %d points", len(pts))
	}
	cp := &CurveProfile{Flag: int(v.Int("flag"))}
	for _, p := range pts {
		h1, h2 := p.Floats("h1_loc"), p.Floats("h2_loc")
		if len(h1) < 2 || len(h2) < 2 {
			return nil, errors.New("bevel: the custom profile's points have no handles")
		}
		cp.Points = append(cp.Points, ProfilePoint{X: p.Float("x"), Y: p.Float("y"), H1: int(p.Int("h1")), H2: int(p.Int("h2")), H1Loc: [2]float64{h1[0], h1[1]}, H2Loc: [2]float64{h2[0], h2[1]}})
	}
	return cp, nil
}

type pt2 = [2]float64

func sub2(a, b pt2) pt2           { return pt2{a[0] - b[0], a[1] - b[1]} }
func add2(a, b pt2) pt2           { return pt2{a[0] + b[0], a[1] + b[1]} }
func scale2(a pt2, s float64) pt2 { return pt2{a[0] * s, a[1] * s} }
func len2(a pt2) float64          { return math.Hypot(a[0], a[1]) }

// computeHandles returns every point's handles as Blender recomputes them: an automatic handle lies along the sum of the unit directions in from the point before and out to the point after, as long as profileAutoHandle times its own neighbouring chord, an end point's along its one chord; a vector handle a third of the way to its neighbour, an end point's missing side mirroring the other; free and aligned handles stay where they are stored. Where the path turns straight back the automatic direction is Blender's by a rule not found, and the stored handles stay.
func (cp *CurveProfile) computeHandles() [][2]pt2 {
	ps := cp.Points
	n := len(ps)
	out := make([][2]pt2, n)
	for i, p := range ps {
		at := pt2{p.X, p.Y}
		h1, h2 := p.H1Loc, p.H2Loc
		var prev, next *pt2
		if i > 0 {
			prev = &pt2{ps[i-1].X, ps[i-1].Y}
		}
		if i+1 < n {
			next = &pt2{ps[i+1].X, ps[i+1].Y}
		}
		if p.H1 == profileAuto || p.H2 == profileAuto {
			var t pt2
			switch {
			case prev == nil && next == nil:
			case prev == nil:
				d := sub2(*next, at)
				t = scale2(d, 1/len2(d))
			case next == nil:
				d := sub2(at, *prev)
				t = scale2(d, 1/len2(d))
			default:
				da, db := sub2(at, *prev), sub2(*next, at)
				t = add2(scale2(da, 1/len2(da)), scale2(db, 1/len2(db)))
			}
			lt := len2(t)
			var u pt2
			if lt > 0 {
				u = scale2(t, 1/lt)
			}
			var la, lb float64
			if prev != nil {
				la = len2(sub2(at, *prev))
			} else if next != nil {
				la = len2(sub2(*next, at))
			}
			if next != nil {
				lb = len2(sub2(*next, at))
			} else if prev != nil {
				lb = len2(sub2(at, *prev))
			}
			if lt > 1e-6*(la+lb) {
				if p.H1 == profileAuto {
					h1 = sub2(at, scale2(u, la*profileAutoHandle))
				}
				if p.H2 == profileAuto {
					h2 = add2(at, scale2(u, lb*profileAutoHandle))
				}
			}
		}
		if p.H1 == profileVector {
			if prev != nil {
				h1 = add2(at, scale2(sub2(*prev, at), 1.0/3))
			} else if next != nil {
				h1 = sub2(at, scale2(sub2(*next, at), 1.0/3))
			}
		}
		if p.H2 == profileVector {
			if next != nil {
				h2 = add2(at, scale2(sub2(*next, at), 1.0/3))
			} else if prev != nil {
				h2 = sub2(at, scale2(sub2(*prev, at), 1.0/3))
			}
		}
		out[i] = [2]pt2{h1, h2}
	}
	return out
}

// handles returns the handles Blender samples with: automatic and vector ones recomputed, except that one within 1e-5 of its stored place keeps the stored place, which is Blender's own result in float32, so that segments whose curvatures tie to rounding rank as in Blender; the others as stored.
func (cp *CurveProfile) handles() [][2]pt2 {
	comp := cp.computeHandles()
	out := make([][2]pt2, len(cp.Points))
	for i, p := range cp.Points {
		for k, t := range [2]int{p.H1, p.H2} {
			stored := [2]pt2{p.H1Loc, p.H2Loc}[k]
			out[i][k] = stored
			if (t == profileAuto || t == profileVector) && len2(sub2(stored, comp[i][k])) >= 1e-5 {
				out[i][k] = comp[i][k]
			}
		}
	}
	return out
}

// profileEdge is a segment of the path, a cubic Bezier curve.
type profileEdge [4]pt2

func bezier2(e profileEdge, t float64) pt2 {
	u := 1 - t
	var out pt2
	for i := range 2 {
		out[i] = u*u*u*e[0][i] + 3*u*u*t*e[1][i] + 3*u*t*t*e[2][i] + t*t*t*e[3][i]
	}
	return out
}

func (cp *CurveProfile) edges(hs [][2]pt2) []profileEdge {
	out := make([]profileEdge, len(cp.Points)-1)
	for i := range out {
		a, b := cp.Points[i], cp.Points[i+1]
		out[i] = profileEdge{{a.X, a.Y}, hs[i][1], hs[i+1][0], {b.X, b.Y}}
	}
	return out
}

// curvature is the angle between a segment's start handle direction and its end handle direction, computed in float32 as Blender evidently computes it, since equal curvatures rank by its rounding: each direction normalised by multiplying by the reciprocal of its length, and the angle between unit vectors u and v 2 asin(|u - v|/2), or pi - 2 asin(|u + v|/2) when they point apart.
func curvature(e profileEdge) float32 {
	var f [4][2]float32
	for i := range e {
		f[i] = [2]float32{float32(e[i][0]), float32(e[i][1])}
	}
	// The conversions round each product, so that no architecture fuses them into the sum.
	dot := func(a, b [2]float32) float32 { return float32(a[0]*b[0]) + float32(a[1]*b[1]) }
	unit := func(a, b [2]float32) [2]float32 {
		v := [2]float32{a[0] - b[0], a[1] - b[1]}
		d := dot(v, v)
		if d == 0 {
			return [2]float32{}
		}
		il := 1 / float32(math.Sqrt(float64(d)))
		return [2]float32{v[0] * il, v[1] * il}
	}
	u, v := unit(f[1], f[0]), unit(f[3], f[2])
	half := func(w [2]float32) float64 {
		return math.Asin(min(1, float64(float32(math.Sqrt(float64(dot(w, w)))))/2))
	}
	if dot(u, v) >= 0 {
		return float32(2 * half([2]float32{u[0] - v[0], u[1] - v[1]}))
	}
	return float32(math.Pi - 2*half([2]float32{u[0] + v[0], u[1] + v[1]}))
}

// bsdQsort sorts a in place exactly as the 4.4BSD and FreeBSD qsort does (Bentley and McIlroy, "Engineering a Sort Function", 1993): a median-of-three pivot, the pseudo-median of nine above 40 elements, a three-way partition with equal keys swapped to the ends, and insertion sort when a partition pass swaps nothing; Blender evidently switches to insertion sort below 8 elements, one more than the published 7. Blender ranks a profile's segments with this sort and a comparator that never answers -1 (rankEdges), which leaves 8 or more segments in an order no correct sort gives, and Blender's samples follow that order (3840 random samplings matched).
func bsdQsort(a []int, cmp func(x, y int) int) {
	med3 := func(i, j, k int) int {
		if cmp(a[i], a[j]) < 0 {
			if cmp(a[j], a[k]) < 0 {
				return j
			}
			if cmp(a[i], a[k]) < 0 {
				return k
			}
			return i
		}
		if cmp(a[j], a[k]) > 0 {
			return j
		}
		if cmp(a[i], a[k]) < 0 {
			return i
		}
		return k
	}
	ins := func(lo, n int) {
		for pm := lo + 1; pm < lo+n; pm++ {
			for pl := pm; pl > lo && cmp(a[pl-1], a[pl]) > 0; pl-- {
				a[pl-1], a[pl] = a[pl], a[pl-1]
			}
		}
	}
	vecswap := func(i, j, n int) {
		for t := range n {
			a[i+t], a[j+t] = a[j+t], a[i+t]
		}
	}
	var qs func(lo, n int)
	qs = func(lo, n int) {
		for {
			swapped := false
			if n < 8 {
				ins(lo, n)
				return
			}
			pm := lo + n/2
			pl, pn := lo, lo+n-1
			if n > 40 {
				d := n / 8
				pl, pm, pn = med3(pl, pl+d, pl+2*d), med3(pm-d, pm, pm+d), med3(pn-2*d, pn-d, pn)
			}
			pm = med3(pl, pm, pn)
			a[lo], a[pm] = a[pm], a[lo]
			pa, pb := lo+1, lo+1
			pc, pd := lo+n-1, lo+n-1
			for {
				for pb <= pc {
					r := cmp(a[pb], a[lo])
					if r > 0 {
						break
					}
					if r == 0 {
						swapped = true
						a[pa], a[pb] = a[pb], a[pa]
						pa++
					}
					pb++
				}
				for pb <= pc {
					r := cmp(a[pc], a[lo])
					if r < 0 {
						break
					}
					if r == 0 {
						swapped = true
						a[pc], a[pd] = a[pd], a[pc]
						pd--
					}
					pc--
				}
				if pb > pc {
					break
				}
				a[pb], a[pc] = a[pc], a[pb]
				swapped = true
				pb++
				pc--
			}
			if !swapped {
				ins(lo, n)
				return
			}
			pn = lo + n
			r := min(pa-lo, pb-pa)
			vecswap(lo, pb-r, r)
			r = min(pd-pc, pn-pd-1)
			vecswap(pb, pn-r, r)
			if pb-pa > 1 {
				qs(lo, pb-pa)
			}
			if pd-pc > 1 {
				lo, n = pn-(pd-pc), pd-pc
				continue
			}
			return
		}
	}
	qs(0, len(a))
}

// rankEdges returns the segments in the order Blender gives them samples: sorted by bsdQsort with a comparator answering 1 when the first is no more curved than the second and 0 otherwise, then taken from the front.
func rankEdges(curv []float32) []int {
	a := make([]int, len(curv))
	for i := range a {
		a[i] = i
	}
	bsdQsort(a, func(i, j int) int {
		if curv[i] <= curv[j] {
			return 1
		}
		return 0
	})
	return a
}

// samplesPerEdge is how many of n samples each segment takes: with fewer samples than segments one each for the first n ranked; otherwise one each, and the rest shared evenly among the curved segments (those not between two vector handles, or all of them with flag 4 or when none is curved), the remainder going one each to the first of the ranking of all segments, curved or not.
func (cp *CurveProfile) samplesPerEdge(edges []profileEdge, n, flag int) []int {
	E := len(edges)
	curv := make([]float32, E)
	for i, e := range edges {
		curv[i] = curvature(e)
	}
	rank := rankEdges(curv)
	counts := make([]int, E)
	if n < E {
		for _, i := range rank[:n] {
			counts[i] = 1
		}
		return counts
	}
	var cand []int
	allStraight := true
	for i := range E {
		counts[i] = 1
		straight := cp.Points[i].H2 == profileVector && cp.Points[i+1].H1 == profileVector
		allStraight = allStraight && straight
		if !straight {
			cand = append(cand, i)
		}
	}
	if flag&profileSampleStraight != 0 || allStraight {
		cand = cand[:0]
		for i := range E {
			cand = append(cand, i)
		}
	}
	R := n - E
	for _, i := range cand {
		counts[i] += R / len(cand)
	}
	for _, i := range rank[:R%len(cand)] {
		counts[i]++
	}
	return counts
}

// polyline samples each segment at its count of even Bezier steps, its own end belonging to the next segment, and ends at the path's last point.
func (cp *CurveProfile) polyline(edges []profileEdge, counts []int) []pt2 {
	var pts []pt2
	for i, e := range edges {
		for j := range counts[i] {
			pts = append(pts, bezier2(e, float64(j)/float64(counts[i])))
		}
	}
	last := cp.Points[len(cp.Points)-1]
	return append(pts, pt2{last.X, last.Y})
}

// evenSamples returns n+1 points spaced at equal lengths along poly.
func evenSamples(poly []pt2, n int) []pt2 {
	L := []float64{0}
	for i := 1; i < len(poly); i++ {
		L = append(L, L[i-1]+len2(sub2(poly[i], poly[i-1])))
	}
	out := make([]pt2, 0, n+1)
	j := 0
	for k := range n {
		s := L[len(L)-1] * float64(k) / float64(n)
		for j+1 < len(L)-1 && L[j+1] <= s {
			j++
		}
		t := 0.0
		if seg := L[j+1] - L[j]; seg > 0 {
			t = (s - L[j]) / seg
		}
		out = append(out, add2(poly[j], scale2(sub2(poly[j+1], poly[j]), t)))
	}
	return append(out, poly[len(poly)-1])
}

// Samples returns the n+1 points of the profile, from (1, 0) to (0, 1), as Blender bevels with them: one sample per segment and the rest shared among the curved segments by samplesPerEdge, at even Bezier steps within each, or with flag 8 spaced by length along a table of profileTablePerEdge samples a segment (shared with straight segments left out); the first and last points are always (1, 0) and (0, 1), even where the first segment takes no sample.
func (cp *CurveProfile) Samples(n int) [][2]float64 {
	hs := cp.handles()
	edges := cp.edges(hs)
	var pts []pt2
	if cp.Flag&profileSampleEven != 0 {
		pts = evenSamples(cp.polyline(edges, cp.samplesPerEdge(edges, profileTablePerEdge*len(edges), 0)), n)
	} else {
		pts = cp.polyline(edges, cp.samplesPerEdge(edges, n, cp.Flag))
	}
	pts[0], pts[n] = pt2{1, 0}, pt2{0, 1}
	return pts
}

// customProfile makes the points of the custom profile between the two vertices of key, from src, whose corner is mid: as for the superellipse its point (x, y) lies at c + x(start - c) + y(end - c), c = start + end - mid, start the end orientProfiles gives (1, 0); where start, mid and end lie within profileFlat of a straight line the points are spaced evenly from start to end instead. It returns the points from key[0].
func (b *beveller) customProfile(key [2]int32, src int32, mid vec3) ([]int32, error) {
	n := b.opts.Segments
	start, ok := b.starts[key]
	if !ok {
		return nil, fmt.Errorf("bevel: the custom profile between vertices %d and %d has no orientation", key[0], key[1])
	}
	end := key[0]
	if start == key[0] {
		end = key[1]
	}
	s, e := b.position(start), b.position(end)
	u, w := sub3(s, mid), sub3(e, mid)
	flat := false
	if lu, lw := len3(u), len3(w); lu > 0 && lw > 0 {
		flat = dot3(u, w)/(lu*lw) < -math.Cos(profileFlat*math.Pi/180)
	}
	c := sub3(add3(s, e), mid)
	ids := []int32{start}
	for i, q := range b.customSamples() {
		if i == 0 || i == n {
			continue
		}
		p := add3(c, add3(scale3(sub3(s, c), q[0]), scale3(sub3(e, c), q[1])))
		if flat {
			p = add3(s, scale3(sub3(e, s), float64(i)/float64(n)))
		}
		ids = append(ids, b.add(p, src))
	}
	ids = append(ids, end)
	if start != key[0] {
		slices.Reverse(ids)
	}
	return ids, nil
}

// customSamples is the custom profile's points at the bevel's number of segments, worked out once.
func (b *beveller) customSamples() [][2]float64 {
	if b.samples == nil {
		b.samples = b.opts.Custom.Samples(b.opts.Segments)
	}
	return b.samples
}

// orientProfiles decides which end of each bevel's profiles the custom profile starts at, as Blender's evaluated meshes show it. An edge alone starts, at both ends, in one of its two faces: at its first vertex (the first the mesh stores it by) it starts at the offset point lower in the mesh's local z, a tie going to the face that runs along the edge from its first vertex to its second. Edges joined at vertices where exactly two bevelled edges meet share their profile there, so such a chain is oriented together: its edge of the lowest index by that rule at its first vertex, each next edge starting at the point the one before starts at where they meet (checked on 60 chains round boxes and 220 round spheres; seeding by the lowest vertex or by each edge's own z fails some). Exact ties Blender's rounding breaks the other way are not reproduced. Where three or more bevelled edges meet, Blender's corner patch of two or more segments is built by a rule not reproduced, which is an error.
func (b *beveller) orientProfiles() error {
	count := map[int32]int{}
	keys := make([][2]int32, 0, len(b.width))
	for k := range b.width {
		count[k[0]]++
		count[k[1]]++
		keys = append(keys, k)
	}
	if b.opts.Segments > 1 {
		for _, v := range slices.Sorted(maps.Keys(count)) {
			if c := count[v]; c >= 3 {
				return fmt.Errorf("bevel: the custom profile at vertex %d, where %d bevelled edges meet, of %d segments, is not evaluated", v, c, b.opts.Segments)
			}
		}
	}
	slices.SortFunc(keys, func(x, y [2]int32) int { return int(b.edgeIndex[x] - b.edgeIndex[y]) })
	// offset is edge k's point at its end v in its face that runs along it from its first vertex (fw) or in the other.
	offset := func(k [2]int32, v int32, fw bool) int32 {
		e := b.edges[b.edgeIndex[k]]
		from := e[1]
		if fw {
			from = e[0]
		}
		for _, c := range b.corners[k] {
			if b.vert(c) != from {
				continue
			}
			if v == from {
				return b.lastOf(c)
			}
			return b.firstOf(b.next[c])
		}
		return -1
	}
	at := map[int32][][2]int32{}
	for _, k := range keys {
		for _, v := range k {
			if count[v] == 2 {
				at[v] = append(at[v], k)
			}
		}
	}
	side := map[[2]int32]bool{}
	for _, k := range keys {
		if _, ok := side[k]; ok {
			continue
		}
		v1 := b.edges[b.edgeIndex[k]][0]
		side[k] = !(b.position(offset(k, v1, false))[2] < b.position(offset(k, v1, true))[2]-1e-7)
		todo := [][2]int32{k}
		for len(todo) > 0 {
			a := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, v := range a {
				for _, nk := range at[v] {
					if _, ok := side[nk]; ok {
						continue
					}
					p := offset(a, v, side[a])
					fw := offset(nk, v, true)
					switch {
					case fw == p:
						side[nk] = true
					case offset(nk, v, false) == p:
						side[nk] = false
					default:
						side[nk] = len3(sub3(b.position(fw), b.position(p))) < len3(sub3(b.position(offset(nk, v, false)), b.position(p)))
					}
					todo = append(todo, nk)
				}
			}
		}
	}
	b.starts = map[[2]int32]int32{}
	for _, k := range keys {
		for _, v := range k {
			s, o := offset(k, v, side[k]), offset(k, v, !side[k])
			pk := edgeKey(s, o)
			if prev, ok := b.starts[pk]; ok && prev != s {
				return fmt.Errorf("bevel: the custom profile's bevels disagree on its orientation at vertex %d", v)
			}
			b.starts[pk] = s
		}
	}
	return nil
}
