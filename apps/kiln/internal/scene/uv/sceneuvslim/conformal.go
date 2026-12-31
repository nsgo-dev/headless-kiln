package sceneuvslim

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsparse"
)

// Conformal lays tris over nv vertices out by Least Squares Conformal Maps (Lévy, Petitjean, Ray and Maillot 2002): with every angle of rests, the triangles' shapes, kept as well as they can be together, vertex a at (0,0) and b at (1,0). Triangles with an empty Rest do not count.
func Conformal(nv int, tris [][3]int32, rests []Rest, a, b int32) [][2]float64 {
	free := make([][3]int32, len(tris))
	elems := make([]sceneuvsparse.Elem, len(tris))
	rhs := make([]float64, 2*nv)
	for t, tri := range tris {
		for k, v := range tri {
			if free[t][k] = v; v == a || v == b {
				free[t][k] = -1
			}
		}
		r := rests[t]
		if !(r.area() > 0) {
			continue
		}
		// The two rows of the triangle's conformality over u and v of each corner: the Cauchy-Riemann equations times the root of its area.
		s := 1 / math.Sqrt(2*r.L*r.Y)
		dx := [3]float64{s * (r.X - r.L), -s * r.X, s * r.L}
		dy := [3]float64{-s * r.Y, s * r.Y, 0}
		var row [2][6]float64
		for k := range 3 {
			row[0][2*k], row[0][2*k+1] = dy[k], -dx[k]
			row[1][2*k], row[1][2*k+1] = dx[k], dy[k]
		}
		for i := range 6 {
			for j := range i + 1 {
				elems[t][sceneuvsparse.At(i, j)] = row[0][i]*row[0][j] + row[1][i]*row[1][j]
			}
		}
		// b's u of 1 goes to the right side.
		for k, v := range tri {
			if v != b {
				continue
			}
			for j, f := range free[t] {
				if f >= 0 {
					rhs[2*f] -= row[0][2*j]*row[0][2*k] + row[1][2*j]*row[1][2*k]
					rhs[2*f+1] -= row[0][2*j+1]*row[0][2*k] + row[1][2*j+1]*row[1][2*k]
				}
			}
		}
	}
	s := sceneuvsparse.NewSolver(nv, free)
	s.Factor(elems)
	x := make([]float64, 2*nv)
	s.Solve(rhs, x)
	uv := make([][2]float64, nv)
	for v := range uv {
		uv[v] = [2]float64{x[2*v], x[2*v+1]}
	}
	uv[b] = [2]float64{1, 0}
	return uv
}

// farPair is two vertices of list far apart: the farthest from the first, and the farthest from that.
func farPair(pos [][3]float64, list []int32) (a, b int32) {
	far := func(from int32) int32 {
		best, most := from, 0.0
		for _, v := range list {
			d := sub3(pos[v], pos[from])
			if dd := dot3(d, d); dd > most {
				best, most = v, dd
			}
		}
		return best
	}
	a = far(list[0])
	return a, far(a)
}
