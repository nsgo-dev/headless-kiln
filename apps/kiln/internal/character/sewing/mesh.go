package sewing

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// panelMesh is a panel triangulated in its own plane, before placement.
type panelMesh struct {
	pts  []v2
	tris [][3]int
	// edgeVerts are the vertices along each outline edge, from its start corner to its end corner.
	edgeVerts [][]int
	// fixed marks the vertices smoothing leaves alone: the outline's and the folds'.
	fixed []bool
	// folds maps each fold edge, its ends in increasing order, to its rest angle in radians.
	folds map[[2]int]float64
	pins  []int
}

// smoothPasses is how many relaxation passes even out the triangles after the lattice is cut to the outline.
const smoothPasses = 6

// edgePaths flattens every edge of a panel's outline.
func edgePaths(pn *Panel) ([][]v2, error) {
	paths := make([][]v2, len(pn.Outline))
	for i := range pn.Outline {
		p, err := edgePath(pn.Outline, i)
		if err != nil {
			return nil, fmt.Errorf("panel %q edge %d: %w", pn.Name, i, err)
		}
		paths[i] = p
	}
	return paths, nil
}

// triangulatePanel meshes a panel at target edge length h (cm), each outline edge i cut into counts[i] pieces: an isotropic mesh of a triangular lattice laid along the grain, cut to the outline and relaxed, with every outline and fold piece an edge.
func triangulatePanel(pn *Panel, paths [][]v2, counts []int, h float64) (*panelMesh, error) {
	m := &panelMesh{folds: map[[2]int]float64{}}
	var boundary []v2
	for e, path := range paths {
		samples := resample(path, counts[e])
		boundary = append(boundary, samples[:len(samples)-1]...)
	}
	m.pts = append(m.pts, boundary...)
	nb := len(boundary)
	first := 0
	for e := range paths {
		vs := make([]int, counts[e]+1)
		for k := range vs {
			vs[k] = (first + k) % nb
		}
		m.edgeVerts = append(m.edgeVerts, vs)
		first += counts[e]
	}
	corner := make([]bool, nb)
	for _, vs := range m.edgeVerts {
		corner[vs[0]] = true
	}
	if math.Abs(polygonArea(boundary)) < h*h {
		return nil, fmt.Errorf("panel %q is smaller than one triangle", pn.Name)
	}
	if selfIntersects(boundary) {
		return nil, fmt.Errorf("panel %q's outline crosses itself", pn.Name)
	}
	var cons [][2]int
	for i := range nb {
		cons = append(cons, [2]int{i, (i + 1) % nb})
	}
	boundaryDist := func(p v2) float64 {
		d := math.Inf(1)
		for i := range nb {
			d = min(d, segDist(p, boundary[i], boundary[(i+1)%nb]))
		}
		return d
	}

	// Folds: each a chain of points about h apart, its ends on the outline's nearest vertex when they lie on the outline.
	var foldSegs [][2]v2
	for fi, f := range pn.Folds {
		// An end on the outline takes the nearest outline vertex, moved onto it unless it is a corner.
		end := func(p v2) (int, error) {
			if boundaryDist(p) <= 0.5*h {
				best := 0
				for i := range nb {
					if len2(sub2(boundary[i], p)) < len2(sub2(boundary[best], p)) {
						best = i
					}
				}
				if !corner[best] {
					boundary[best] = p
					m.pts[best] = p
				}
				return best, nil
			}
			if !pointInPolygon(boundary, p) {
				return 0, fmt.Errorf("panel %q fold %d ends outside the panel at %v", pn.Name, fi, p)
			}
			m.pts = append(m.pts, p)
			return len(m.pts) - 1, nil
		}
		a, err := end(f.From)
		if err != nil {
			return nil, err
		}
		b, err := end(f.To)
		if err != nil {
			return nil, err
		}
		pa, pb := m.pts[a], m.pts[b]
		n := max(1, int(math.Round(len2(sub2(pb, pa))/h)))
		chain := []int{a}
		for k := 1; k < n; k++ {
			q := lerp2(pa, pb, float64(k)/float64(n))
			if !pointInPolygon(boundary, q) || boundaryDist(q) < 0.3*h {
				return nil, fmt.Errorf("panel %q fold %d leaves the panel", pn.Name, fi)
			}
			m.pts = append(m.pts, q)
			chain = append(chain, len(m.pts)-1)
		}
		chain = append(chain, b)
		for k := 1; k < len(chain); k++ {
			cons = append(cons, [2]int{chain[k-1], chain[k]})
			key := [2]int{min(chain[k-1], chain[k]), max(chain[k-1], chain[k])}
			m.folds[key] = f.Angle * math.Pi / 180
		}
		foldSegs = append(foldSegs, [2]v2{pa, pb})
	}
	nFixed := len(m.pts)

	// Interior: a triangular lattice with rows along the grain.
	g := v2{0, 1}
	if pn.Grain != nil {
		g = scale2(*pn.Grain, 1/len2(*pn.Grain))
	}
	c := v2{-g[1], g[0]}
	lo, hi := v2{math.Inf(1), math.Inf(1)}, v2{math.Inf(-1), math.Inf(-1)}
	for _, p := range boundary {
		q := v2{dot2(p, g), dot2(p, c)}
		lo, hi = v2{min(lo[0], q[0]), min(lo[1], q[1])}, v2{max(hi[0], q[0]), max(hi[1], q[1])}
	}
	rowH := h * math.Sqrt(3) / 2
	for j := 0; lo[1]+float64(j)*rowH <= hi[1]; j++ {
		shift := 0.0
		if j%2 == 1 {
			shift = h / 2
		}
		for i := 0; lo[0]+shift+float64(i)*h <= hi[0]; i++ {
			a, b := lo[0]+shift+float64(i)*h, lo[1]+float64(j)*rowH
			p := add2(scale2(g, a), scale2(c, b))
			if !pointInPolygon(boundary, p) || boundaryDist(p) < 0.55*h {
				continue
			}
			near := false
			for _, s := range foldSegs {
				if segDist(p, s[0], s[1]) < 0.55*h {
					near = true
					break
				}
			}
			if !near {
				m.pts = append(m.pts, p)
			}
		}
	}

	mm := make([][2]float64, len(m.pts))
	for i, p := range m.pts {
		mm[i] = [2]float64{p[0] * 10, p[1] * 10}
	}
	tris, err := rig2d.Triangulate(mm, cons)
	if err != nil {
		return nil, fmt.Errorf("panel %q: %w", pn.Name, err)
	}
	for _, t := range tris {
		ctr := scale2(add2(add2(m.pts[t[0]], m.pts[t[1]]), m.pts[t[2]]), 1.0/3)
		if pointInPolygon(boundary, ctr) {
			m.tris = append(m.tris, t)
		}
	}
	used := make([]bool, len(m.pts))
	edges := map[[2]int]bool{}
	for _, t := range m.tris {
		for k := range 3 {
			used[t[k]] = true
			a, b := t[k], t[(k+1)%3]
			edges[[2]int{min(a, b), max(a, b)}] = true
		}
	}
	for _, cn := range cons {
		if !edges[[2]int{min(cn[0], cn[1]), max(cn[0], cn[1])}] {
			return nil, fmt.Errorf("panel %q: its outline or a fold is not an edge of its mesh; raise -edge", pn.Name)
		}
	}
	for i, u := range used {
		if !u {
			return nil, fmt.Errorf("panel %q: point %v lies in no triangle", pn.Name, m.pts[i])
		}
	}
	m.fixed = make([]bool, len(m.pts))
	for i := range nFixed {
		m.fixed[i] = true
	}
	m.relax()
	for _, pin := range pn.Pins {
		if !pointInPolygon(boundary, pin) && boundaryDist(pin) > 0.5*h {
			return nil, fmt.Errorf("panel %q: pin %v is outside the panel", pn.Name, pin)
		}
		best := 0
		for i, p := range m.pts {
			if len2(sub2(p, pin)) < len2(sub2(m.pts[best], pin)) {
				best = i
			}
		}
		m.pins = append(m.pins, best)
	}
	return m, nil
}

// relax moves every free vertex toward the centre of its neighbours, a step at a time and never so far that a triangle round it flips, so the cut lattice's ragged rows next to the outline even out.
func (m *panelMesh) relax() {
	nbr := make([][]int, len(m.pts))
	inc := make([][]int, len(m.pts))
	addN := func(a, b int) {
		for _, x := range nbr[a] {
			if x == b {
				return
			}
		}
		nbr[a] = append(nbr[a], b)
	}
	for ti, t := range m.tris {
		for k := range 3 {
			addN(t[k], t[(k+1)%3])
			addN(t[(k+1)%3], t[k])
			inc[t[k]] = append(inc[t[k]], ti)
		}
	}
	area := func(t [3]int) float64 {
		return cross2(sub2(m.pts[t[1]], m.pts[t[0]]), sub2(m.pts[t[2]], m.pts[t[0]]))
	}
	for range smoothPasses {
		for v := range m.pts {
			if m.fixed[v] || len(nbr[v]) == 0 {
				continue
			}
			var c v2
			for _, u := range nbr[v] {
				c = add2(c, m.pts[u])
			}
			c = scale2(c, 1/float64(len(nbr[v])))
			old := m.pts[v]
			m.pts[v] = lerp2(old, c, 0.6)
			for _, ti := range inc[v] {
				if area(m.tris[ti]) <= 1e-9 {
					m.pts[v] = old
					break
				}
			}
		}
	}
}
