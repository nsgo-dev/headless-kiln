package blendgen

import (
	"errors"
	"fmt"
	"math"
)

// This file builds the corner patches of a bevel of two or more segments where three or more bevelled edges meet, and the patch a vertex bevel of two or more segments closes each vertex with, as Blender 5.2 builds them. Every rule was established by evaluating meshes in Blender through its Python API and comparing their vertices, and by testing published subdivision schemes (Catmull-Clark and the cubic B-spline curve's boundary rule) as hypotheses; no Blender code was read.
//
// A patch of k corners B[0..k-1], the points where two offsets meet in a face (or for a vertex bevel the new vertices on the vertex's edges), listed the way the patch's faces wind round it, is k sector grids g[i][j][q] of (h+1) by (h+1) points, h = n/2 for n segments: j steps along the boundary from B[i] towards B[i+1] and q along it from B[i] towards B[i-1]. With n even neighbouring sectors share their inner lines, g[i][j][h] = g[i-1][h][j], round one centre; with n odd the sectors are apart, joined by strips of quads round a k-sided face in the middle. Blender's patches have this topology and winding for k from 3 to 8, n odd and even, and mirrored corners.
//
// Blender builds the grid at P, the least power of two of at least n segments, from a grid of two segments by repeated subdivision (vmeshSubdivide), and samples the result at n where P differs from n.

// vmeshD is the d of the rule that moves a patch's centre after each Catmull-Clark step (vmeshSubdivide), by the number of corners: fitted to the patches Blender makes, to 2e-6 for 3 corners (on box corners of 4 to 32 segments of every profile shape) and to 1e-5 for 5 to 8 (on pyramid apexes of 2 to 16 segments); 4 corners are plain Catmull-Clark. No closed form was found, and patches of more corners, not measured, are errors.
var vmeshD = map[int]float64{3: 0.0652463, 4: 0.25, 5: 0.4019598, 6: 0.5233997, 7: 0.6170090, 8: 0.6883701}

// vgrid is a patch's sector grids, g[i][j][q].
type vgrid [][][]vec3

func newVgrid(k, h int) vgrid {
	g := make(vgrid, k)
	for i := range g {
		g[i] = make([][]vec3, h+1)
		for j := range g[i] {
			g[i][j] = make([]vec3, h+1)
		}
	}
	return g
}

// pow2 is the least power of two of at least n.
func pow2(n int) int {
	p := 1
	for p < n {
		p *= 2
	}
	return p
}

// equalChord returns the n+1 points of Blender's profile of shape s from (1, 0) to (0, 1), the mirror image of superellipse's.
func equalChord(n int, s float64) [][2]float64 {
	pts := superellipse(n, s)
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{p[1], p[0]}
	}
	return out
}

// profileRun is the profile of n segments from a to b whose corner is corner, the unit profile mapped onto the parallelogram about its centre a + b - corner.
func profileRun(a, b, corner vec3, n int, s float64) []vec3 {
	if flatProfile(a, b, corner) {
		return evenRun(a, b, n)
	}
	c := sub3(add3(a, b), corner)
	out := make([]vec3, 0, n+1)
	for _, q := range equalChord(n, s) {
		out = append(out, add3(c, add3(scale3(sub3(a, c), q[0]), scale3(sub3(b, c), q[1]))))
	}
	return out
}

// flatProfile says whether the ends a and b of a profile and its corner lie so near a straight line (profileFlat) that Blender spaces the profile's points evenly between its ends.
func flatProfile(a, b, corner vec3) bool {
	x, y := sub3(a, corner), sub3(b, corner)
	lx, ly := len3(x), len3(y)
	return lx < 1e-9 || ly < 1e-9 || math.Abs(dot3(x, y))/(lx*ly) > math.Cos(profileFlat*math.Pi/180)
}

// evenRun returns the n+1 points that divide the line from a to b evenly.
func evenRun(a, b vec3, n int) []vec3 {
	out := make([]vec3, n+1)
	for t := range out {
		out[t] = add3(a, scale3(sub3(b, a), float64(t)/float64(n)))
	}
	return out
}

// setRuns writes the boundary runs, each of 2h+1 points from B[i] to B[i+1], into g's sectors.
func setRuns(g vgrid, runs [][]vec3) {
	k, h := len(g), len(g[0])-1
	for i := range k {
		for j := 0; j <= h; j++ {
			g[i][j][0] = runs[i][j]
			g[(i+1)%k][0][j] = runs[i][len(runs[i])-1-j]
		}
	}
}

// controlRuns returns the boundary a subdivision level starts from: each run's points 1 to h, from B[i] up to and including its middle, moved by the inverse of the cubic B-spline's boundary rule, (8b[t] - b[t-1] - b[t+1])/6, and its second half left on the profile. Moving only the first half is what makes Blender's sectors slightly lopsided, which shows from 8 segments up on all but the straight profile; moving both halves, or recomputing the profile at each level, misses Blender's points by 1e-4.
func controlRuns(runs [][]vec3, h int) [][]vec3 {
	out := make([][]vec3, len(runs))
	for i, run := range runs {
		rr := append([]vec3(nil), run...)
		for t := 1; t <= h; t++ {
			rr[t] = scale3(sub3(sub3(scale3(run[t], 8), run[t-1]), run[t+1]), 1.0/6)
		}
		out[i] = rr
	}
	return out
}

// subsample returns every (P/l)-th point of each run of P segments.
func subsample(runs [][]vec3, P, l int) [][]vec3 {
	out := make([][]vec3, len(runs))
	for i, r := range runs {
		for t := 0; t < len(r); t += P / l {
			out[i] = append(out[i], r[t])
		}
	}
	return out
}

// vmeshKey names a patch vertex by its sector and grid position, sectors that share a point naming it alike: for n even the centre is (0, h, h) and a point on a sector's line q = h is the neighbouring sector's.
func vmeshKey(k, h, n, i, j, q int) [3]int {
	if n%2 == 0 {
		switch {
		case j == h && q == h:
			return [3]int{0, h, h}
		case q == h:
			return [3]int{(i - 1 + k) % k, h, j}
		}
	}
	return [3]int{i, j, q}
}

// vmeshFaces returns a patch's faces by the keys of their vertices, wound as Blender's: each sector's quads, and for n odd the strips between sectors and the k-sided face in the middle.
func vmeshFaces(k, n int) [][][3]int {
	h := n / 2
	key := func(i, j, q int) [3]int { return vmeshKey(k, h, n, i, j, q) }
	var out [][][3]int
	for i := range k {
		for j := range h {
			for q := range h {
				out = append(out, [][3]int{key(i, j, q), key(i, j+1, q), key(i, j+1, q+1), key(i, j, q+1)})
			}
		}
	}
	if n%2 == 1 {
		for i := range k {
			p := (i - 1 + k) % k
			for j := range h {
				out = append(out, [][3]int{key(i, j, h), key(i, j+1, h), key(p, h, j+1), key(p, h, j)})
			}
		}
		mid := make([][3]int, k)
		for i := range k {
			mid[i] = key(i, h, h)
		}
		out = append(out, mid)
	}
	return out
}

// vmeshCC is one Catmull-Clark step of an even patch g, its boundary vertices kept and its boundary edges halved (the caller then replaces the boundary and the centre), with the old centre, the mean of its edge neighbours and the mean of the centroids of its faces, which the centre rule moves the new centre by.
func vmeshCC(g vgrid) (vgrid, [3]vec3) {
	k, h := len(g), len(g[0])-1
	n := 2 * h
	ids := map[[3]int]int{}
	var P []vec3
	id := func(i, j, q int) int {
		key := vmeshKey(k, h, n, i, j, q)
		if v, ok := ids[key]; ok {
			return v
		}
		ids[key] = len(P)
		P = append(P, g[key[0]][key[1]][key[2]])
		return ids[key]
	}
	faces := make([][4]int, 0, k*h*h)
	for i := range k {
		for j := range h {
			for q := range h {
				faces = append(faces, [4]int{id(i, j, q), id(i, j+1, q), id(i, j+1, q+1), id(i, j, q+1)})
			}
		}
	}
	boundary := map[int]bool{}
	for i := range k {
		for j := 0; j <= h; j++ {
			boundary[id(i, j, 0)], boundary[id(i, 0, j)] = true, true
		}
	}
	fp := make([]vec3, len(faces))
	type edge struct{ a, b int }
	ef := map[edge][]int{}
	vf := make([][]int, len(P))
	ve := make([][]edge, len(P))
	for f, fc := range faces {
		for _, v := range fc {
			fp[f] = add3(fp[f], scale3(P[v], 0.25))
			vf[v] = append(vf[v], f)
		}
		for c := range 4 {
			a, b := fc[c], fc[(c+1)%4]
			e := edge{min(a, b), max(a, b)}
			if len(ef[e]) == 0 {
				ve[a], ve[b] = append(ve[a], e), append(ve[b], e)
			}
			ef[e] = append(ef[e], f)
		}
	}
	ep := map[edge]vec3{}
	for e, fs := range ef {
		if len(fs) == 2 {
			ep[e] = scale3(add3(add3(P[e.a], P[e.b]), add3(fp[fs[0]], fp[fs[1]])), 0.25)
		} else {
			ep[e] = scale3(add3(P[e.a], P[e.b]), 0.5)
		}
	}
	vp := append([]vec3(nil), P...)
	for v := range P {
		if boundary[v] {
			continue
		}
		var Q, R vec3
		for _, f := range vf[v] {
			Q = add3(Q, fp[f])
		}
		for _, e := range ve[v] {
			R = add3(R, scale3(add3(P[e.a], P[e.b]), 0.5))
		}
		m := float64(len(ve[v]))
		Q, R = scale3(Q, 1/float64(len(vf[v]))), scale3(R, 1/m)
		vp[v] = scale3(add3(add3(Q, scale3(R, 2)), scale3(P[v], m-3)), 1/m)
	}
	H := 2 * h
	out := newVgrid(k, H)
	for i := range k {
		for j := 0; j <= H; j++ {
			for q := 0; q <= H; q++ {
				switch {
				case j%2 == 0 && q%2 == 0:
					out[i][j][q] = vp[id(i, j/2, q/2)]
				case j%2 == 1 && q%2 == 1:
					a, b, c, d := id(i, j/2, q/2), id(i, j/2+1, q/2), id(i, j/2+1, q/2+1), id(i, j/2, q/2+1)
					out[i][j][q] = scale3(add3(add3(P[a], P[b]), add3(P[c], P[d])), 0.25)
				default:
					a, b := id(i, j/2, q/2), id(i, (j+1)/2, (q+1)/2)
					out[i][j][q] = ep[edge{min(a, b), max(a, b)}]
				}
			}
		}
	}
	return out, vmeshRing(g)
}

// vmeshRing is an even patch's centre, the mean of its edge neighbours and the mean of the centroids of its faces.
func vmeshRing(g vgrid) [3]vec3 {
	k, h := len(g), len(g[0])-1
	v := g[0][h][h]
	var e, f vec3
	for i := range k {
		e = add3(e, g[i][h-1][h])
		f = add3(f, scale3(add3(add3(g[i][h-1][h-1], g[i][h][h-1]), add3(g[i][h-1][h], v)), 0.25))
	}
	return [3]vec3{v, scale3(e, 1/float64(k)), scale3(f, 1/float64(k))}
}

// vmeshCentre moves a patch's centre after a subdivision step: v' = (1/4 + d)v + e/4 + (1/2 - d)f, v the old centre, e the mean of its edge neighbours and f of its faces' centroids, d by the number of corners (vmeshD). The weight of e came out as 1/4 for every k in free fits, so d alone tells the corners apart; 4 corners give plain Catmull-Clark.
func vmeshCentre(ring [3]vec3, k int) vec3 {
	d := vmeshD[k]
	return add3(add3(scale3(ring[0], 0.25+d), scale3(ring[1], 0.25)), scale3(ring[2], 0.5-d))
}

// vmeshSubdivide is the pipeline every patch of P segments, a power of two of at least 4, comes from, the runs being its boundary profiles at P segments: a grid of two segments whose boundary is the controlRuns of the runs at two segments and whose centre is c2; then, until it has P segments, one Catmull-Clark step, its centre moved by vmeshCentre, and its boundary replaced by the controlRuns of the runs subsampled at its new number of segments (the finest profile subsampled: profiles recomputed at each level miss Blender's points by 1e-4 at 16 segments), the last level taking the runs subsampled without the control rule.
func vmeshSubdivide(k int, runs [][]vec3, P int, c2 vec3) vgrid {
	g := newVgrid(k, 1)
	for i := range k {
		g[i][1][1] = c2
	}
	setRuns(g, controlRuns(subsample(runs, P, 2), 1))
	for h := 1; ; {
		fine, ring := vmeshCC(g)
		h *= 2
		c := vmeshCentre(ring, k)
		for i := range k {
			fine[i][h][h] = c
		}
		if 2*h >= P {
			setRuns(fine, subsample(runs, P, 2*h))
			return fine
		}
		setRuns(fine, controlRuns(subsample(runs, P, 2*h), h))
		g = fine
	}
}

// vmeshTwo is a patch of two segments by the same rule: the centre rule applied once to the grid of two segments whose centre is c2 and whose boundary is the controlRuns of the runs.
func vmeshTwo(k int, runs [][]vec3, c2 vec3) vgrid {
	g := newVgrid(k, 1)
	for i := range k {
		g[i][1][1] = c2
	}
	setRuns(g, controlRuns(runs, 1))
	c := vmeshCentre(vmeshRing(g), k)
	out := newVgrid(k, 1)
	setRuns(out, runs)
	for i := range k {
		out[i][1][1] = c
	}
	return out
}

// bilinear samples grid g at (u, v), in grid steps.
func bilinear(g [][]vec3, u, v float64) vec3 {
	i := min(int(math.Floor(u)), len(g)-2)
	j := min(int(math.Floor(v)), len(g)-2)
	a, b := u-float64(i), v-float64(j)
	return add3(add3(scale3(g[i][j], (1-a)*(1-b)), scale3(g[i+1][j], a*(1-b))), add3(scale3(g[i][j+1], (1-a)*b), scale3(g[i+1][j+1], a*b)))
}

// cubeTurn turns a point of the unit corner's first sector into the second's (turn 1) or third's (turn 2), the corners at the axes x, y and z in turn.
func cubeTurn(p vec3, turn int) vec3 {
	switch turn {
	case 1:
		return vec3{p[2], p[0], p[1]}
	case 2:
		return vec3{p[1], p[2], p[0]}
	}
	return p
}

// canonicalPatch is the patch of n segments of profile shape s on the unit corner, its corners at the axes x, y and z, its boundary the profile's quarters in the coordinate planes, every point on the superellipsoid |x|^r + |y|^r + |z|^r = 1, as Blender makes it for the corners isCubeCorner accepts (checked on box corners of 2 to 32 segments, all shapes, to 3e-7):
//
//   - for the square profile (shape at least 0.95) the uniform grid of the cube's faces, g[0][j][q] = (1, 2j/n, 2q/n);
//   - for two segments a centre on the superellipsoid's diagonal, 3^(-1/r)(1, 1, 1);
//   - otherwise the pipeline at P (vmeshSubdivide), its grid of two segments centred at f/sqrt(3)(1, 1, 1), f 1 for r below 1.5 and 1.4 from 1.5 up (the switch lies between r = 1.4986 and 1.5006), sampled bilinearly at (jP/n, qP/n) and each point scaled about the origin onto the superellipsoid. For n not a power of two this also gives the boundary Blender gives such a patch: its profiles at P segments, read at even steps along the polyline and pushed back onto the curve, not the equal chords of an edge's profile.
func canonicalPatch(s float64, n int) vgrid {
	h := n / 2
	r := superExponent(s)
	g := newVgrid(3, h)
	if math.IsInf(r, 1) {
		for j := 0; j <= h; j++ {
			for q := 0; q <= h; q++ {
				p := vec3{1, 2 * float64(j) / float64(n), 2 * float64(q) / float64(n)}
				for i := range 3 {
					g[i][j][q] = cubeTurn(p, i)
				}
			}
		}
		return g
	}
	runs := func(N int) [][]vec3 {
		var run []vec3
		for _, q := range equalChord(N, s) {
			run = append(run, vec3{q[0], q[1], 0})
		}
		out := [][]vec3{run, nil, nil}
		for i := 1; i < 3; i++ {
			for _, p := range run {
				out[i] = append(out[i], cubeTurn(p, i))
			}
		}
		return out
	}
	if n == 2 {
		setRuns(g, runs(2))
		c := math.Pow(3, -1/r)
		for i := range 3 {
			g[i][1][1] = vec3{c, c, c}
		}
		return g
	}
	P := pow2(n)
	f := 1.0
	if r >= 1.5 {
		f = 1.4
	}
	c := f / math.Sqrt(3)
	fine := vmeshSubdivide(3, runs(P), P, vec3{c, c, c})
	for i := range 3 {
		for j := 0; j <= h; j++ {
			for q := 0; q <= h; q++ {
				p := bilinear(fine[i], float64(j*P)/float64(n), float64(q*P)/float64(n))
				g[i][j][q] = scale3(p, 1/math.Pow(math.Pow(math.Abs(p[0]), r)+math.Pow(math.Abs(p[1]), r)+math.Pow(math.Abs(p[2]), r), 1/r))
			}
		}
	}
	return g
}

// dihedral is the angle in degrees of the solid at edge e[i] of a convex corner, between its faces along e[i-1] and e[i+1].
func dihedral(e []vec3, i int) float64 {
	k := len(e)
	d := norm3(e[i])
	side := func(x vec3) vec3 { return sub3(x, scale3(d, dot3(x, d))) }
	a, b := side(e[(i-1+k)%k]), side(e[(i+1)%k])
	return math.Acos(max(-1, min(1, dot3(norm3(a), norm3(b))))) * 180 / math.Pi
}

// isCubeCorner says whether Blender gives the corner of edges e (unit, from the vertex, e[i] between corners i and i+1) the canonical patch: three edges of equal widths, every dihedral below 135 degrees and the three summing to between 225 and 315, thresholds located on a regular triangular pyramid (between heights 1.142 and 1.143, dihedrals of 75 degrees) and a wedge (apex 45.0 and 45.1 degrees, and 134 and 135), the upper one between 311.4 and 317.1 on boxes sheared along their diagonal, convex and concave, and holding for 100 random tetrahedra; other corners take vmeshFallback's patch.
func isCubeCorner(e []vec3, equal bool) bool {
	if len(e) != 3 || !equal {
		return false
	}
	sum, most := 0.0, 0.0
	for i := range e {
		d := dihedral(e, i)
		sum, most = sum+d, max(most, d)
	}
	return most < 135 && sum >= 225 && sum <= 315
}

// cubePatch maps canonicalPatch onto a real corner of vertex v and corners b: canonical axis i goes to b[i] and (1, 1, 1) to v, x = o + sum of u_i(b[i] - o) with o = (b[0] + b[1] + b[2] - v)/2 (checked on moved and sheared boxes, prisms and low pyramids to 2e-7). Its boundary profiles thus have their corners at b[i] + b[i+1] - o, which on a skewed corner lie off the edges.
func cubePatch(v vec3, b []vec3, n int, s float64) vgrid {
	o := scale3(sub3(add3(add3(b[0], b[1]), b[2]), v), 0.5)
	g := canonicalPatch(s, n)
	for i := range g {
		for j := range g[i] {
			for q, p := range g[i][j] {
				x := o
				for a := range 3 {
					x = add3(x, scale3(sub3(b[a], o), p[a]))
				}
				g[i][j][q] = x
			}
		}
	}
	return g
}

// fallbackLine is t of the profile shape s and n segments, which places the centre of a fallback patch's grid of two segments (vmeshFallback): a line in s for even n and another for odd n, each drifting slightly with n, fitted on pyramids of several heights, an octahedron and corners of three and four edges of unequal widths, which all lie on them to 1e-6. The circle profile, shape 0.5 exactly, is off them up to 11 segments (0.499 and 0.501 follow them).
func fallbackLine(s float64, n int) float64 {
	if circle := [...]float64{2: 0.559, 3: 0.642, 4: 0.551, 5: 0.646, 6: 0.624, 7: 0.646, 8: 0.619, 9: 0.647, 10: 0.639, 11: 0.647}; s == 0.5 && n < len(circle) {
		return circle[n]
	}
	if n%2 == 1 {
		return -0.606004184 + 1.52050309e-4*float64(n) + 2.36350245*s
	}
	return -0.626602955 - 2.92839506e-6*float64(n) + 2.45059958*s
}

// lengths returns the length along run at each of its points.
func lengths(run []vec3) []float64 {
	out := make([]float64, len(run))
	for i := range run[1:] {
		out[i+1] = out[i] + len3(sub3(run[i+1], run[i]))
	}
	return out
}

// alongRun returns where along the finer run fine, in its steps, each point of run lies at the same share of the length.
func alongRun(run, fine []vec3) []float64 {
	a, b := lengths(run), lengths(fine)
	out := make([]float64, len(run))
	for i, x := range a {
		l := x / a[len(a)-1] * b[len(b)-1]
		t := 0
		for t < len(b)-2 && b[t+1] < l {
			t++
		}
		out[i] = float64(t)
		if b[t+1] > b[t] {
			out[i] += (l - b[t]) / (b[t+1] - b[t])
		}
	}
	return out
}

// vmeshFallback is the patch Blender gives every other corner of a bevel of n segments, at vertex v with corners b, and the patch that closes a vertex bevel: the pipeline (vmeshSubdivide) at P, the least power of two of at least n, on the real corner with runs(P) as its boundary, without snapping, its grid of two segments centred at bc + t(v - bc), bc the mean of the corners and t on fallbackLine; for two segments the centre rule applied once (vmeshTwo), its profiles' middles read off the profiles of four segments. Where P is not n the patch is read off the grid of P bilinearly: each boundary point lies as far along its run of P segments, as a share of its length, as the profile of n segments puts it, and an inner point (j, q) at where its row's and its column's boundary points lie, which may be across a sector's line in the next.
func vmeshFallback(v vec3, b []vec3, runs func(int) [][]vec3, n int, s float64) (vgrid, error) {
	k := len(b)
	if _, ok := vmeshD[k]; !ok {
		return nil, fmt.Errorf("a corner patch of %d edges is not evaluated", k)
	}
	if n%2 == 0 && math.IsInf(superExponent(s), 1) {
		return nil, errors.New("a corner patch of the square profile in an even number of segments, other than at a corner of three edges of equal widths, is not evaluated")
	}
	var bc vec3
	for _, p := range b {
		bc = add3(bc, scale3(p, 1/float64(k)))
	}
	c2 := add3(bc, scale3(sub3(v, bc), fallbackLine(s, n)))
	if n == 2 {
		two, four := runs(2), runs(4)
		g := vmeshTwo(k, two, c2)
		for i := range k {
			at := alongRun(two[i], four[i])[1]
			t := min(int(at), 3)
			two[i][1] = add3(four[i][t], scale3(sub3(four[i][t+1], four[i][t]), at-float64(t)))
		}
		setRuns(g, two)
		return g, nil
	}
	P := pow2(n)
	fineRuns := runs(P)
	fine := vmeshSubdivide(k, fineRuns, P, c2)
	if P == n {
		return fine, nil
	}
	at := make([][]float64, k)
	for i, run := range runs(n) {
		at[i] = alongRun(run, fineRuns[i])
	}
	h, half := n/2, float64(P)/2
	g := newVgrid(k, h)
	for i := range k {
		for j := 0; j <= h; j++ {
			for q := 0; q <= h; q++ {
				if n%2 == 0 && j == h && q == h {
					g[i][j][q] = fine[0][P/2][P/2]
					continue
				}
				m, x, y := i, at[i][j], float64(P)-at[(i+k-1)%k][n-q]
				switch {
				case x > half:
					m, x, y = (i+1)%k, y, float64(P)-x
				case y > half:
					m, x, y = (i+k-1)%k, float64(P)-y, x
				}
				g[i][j][q] = bilinear(fine[m], min(x, half), min(y, half))
			}
		}
	}
	return g, nil
}
