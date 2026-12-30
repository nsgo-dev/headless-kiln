package cadcore

import (
	"cmp"
	"slices"
)

// CrossingSides calls cross for every two sides of the closed outlines rings that touch or cross, giving each as its outline and the corner it starts at. Sides that share a vertex are passed over; ids holds the vertex of each outline's corners.
func CrossingSides(rings [][]Vec2, ids [][]int, cross func(r, i, s, j int)) {
	type side struct {
		a, b   Vec2
		va, vb int
		r, i   int
	}
	var sides []side
	for r, pts := range rings {
		for i, a := range pts {
			n := (i + 1) % len(pts)
			sides = append(sides, side{a, pts[n], ids[r][i], ids[r][n], r, i})
		}
	}
	slices.SortFunc(sides, func(x, y side) int {
		return cmp.Or(cmp.Compare(min(x.a.X, x.b.X), min(y.a.X, y.b.X)), cmp.Compare(x.r, y.r), cmp.Compare(x.i, y.i))
	})
	for k, e := range sides {
		for _, f := range sides[k+1:] {
			if min(f.a.X, f.b.X) > max(e.a.X, e.b.X)+1e-9 {
				break
			}
			if e.va != f.va && e.va != f.vb && e.vb != f.va && e.vb != f.vb && segsTouchOrCross2D(e.a, e.b, f.a, f.b) {
				cross(e.r, e.i, f.r, f.i)
			}
		}
	}
}

// FillOutlines is TriangulatePolygon2D without the needles, or triangles of no area along corners in line, that another cut avoids.
func FillOutlines(outer []Vec2, holes [][]Vec2) ([][3]int, error) {
	tris, err := TriangulatePolygon2D(outer, holes)
	if err != nil {
		return nil, err
	}
	EvenTriangles(slices.Concat(append([][]Vec2{outer}, holes...)...), tris)
	return tris, nil
}

// EvenTriangles swaps the edge between two of the counterclockwise triangles tris for the other diagonal wherever that makes the thinner of the two less thin, so ear clipping leaves no needles, or triangles of no area along corners in line, that another cut avoids.
func EvenTriangles(pts []Vec2, tris [][3]int) {
	type halfEdge struct{ a, b int }
	of := make(map[halfEdge]int, len(tris)*3)
	set := func(ti int) {
		t := tris[ti]
		for k := range 3 {
			of[halfEdge{t[k], t[(k+1)%3]}] = ti
		}
	}
	for ti := range tris {
		set(ti)
	}
	even := func(a, b, c int) float64 {
		x, y, z := pts[b].Sub(pts[a]), pts[c].Sub(pts[b]), pts[a].Sub(pts[c])
		return x.Cross(y) / (x.LenSq() + y.LenSq() + z.LenSq())
	}
	for changed, left := true, len(tris); changed && left > 0; left-- {
		changed = false
		for ti := range tris {
			for k := range 3 {
				t := tris[ti]
				a, b, c := t[k], t[(k+1)%3], t[(k+2)%3]
				tj, ok := of[halfEdge{b, a}]
				if !ok || tj == ti {
					continue
				}
				d := tris[tj][0] + tris[tj][1] + tris[tj][2] - a - b
				if _, taken := of[halfEdge{c, d}]; c == d || taken {
					continue
				}
				if _, taken := of[halfEdge{d, c}]; taken {
					continue
				}
				if min(even(c, a, d), even(d, b, c)) <= max(min(even(a, b, c), even(b, a, d)), 0)+1e-9 {
					continue
				}
				delete(of, halfEdge{a, b})
				delete(of, halfEdge{b, a})
				tris[ti], tris[tj] = [3]int{c, a, d}, [3]int{d, b, c}
				set(ti)
				set(tj)
				changed = true
				break
			}
		}
	}
}
