// Package sceneuvslim lays triangles out flat with as little stretch as their shape allows and without turning any over.
//
// It minimizes the symmetric Dirichlet energy, the sum over the triangles of area times |J|² + |J⁻¹|² with J the map from the triangle's own plane to the UVs, which is least where J only turns and grows without bound as a triangle collapses. The steps are those of Scalable Locally Injective Mappings (Rabinovich, Poranne, Panozzo and Sorkine-Hornung, ACM TOG 2017): each solves a quadratic whose gradient is the energy's, reweighted so that it pulls every triangle towards the nearest turn. Once those come close, the quadratic is the energy's own second order one with its negative directions left out (the closed form of Smith, de Goes and Kim, ACM TOG 2019), which gets to the end in a few steps. A step never goes as far as the first triangle to collapse, found as in Smith and Schaefer (ACM TOG 2015), so what starts without a turned triangle stays so.
package sceneuvslim

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsparse"
)

const (
	// thinnest is the least height of a triangle's rest shape as a share of its longest side: one without an area would pin its vertices onto a line that no UVs without a turned triangle have.
	thinnest = 1e-3
	// settled is the share of the energy a step has to win for another to follow, and nearing that below which steps use the energy's own second derivatives.
	settled = 1e-5
	nearing = 5e-2
	// anchor weighs the pull of every vertex to where it is, which keeps the systems definite: moving and turning everything together costs no energy.
	anchor = 1e-7
	// chunk is how many triangles a goroutine takes at a time.
	chunk = 4096
)

// Rest is a triangle laid out flat in its true shape, with corners at (0,0), (L,0) and (X,Y), Y > 0.
type Rest struct{ L, X, Y float64 }

// RestOf is the shape of the triangle p0, p1, p2. One with next to no area, or none, is given a little height.
func RestOf(p0, p1, p2 [3]float64) Rest {
	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	e1, e2 := sub(p1, p0), sub(p2, p0)
	e3 := sub(e2, e1)
	longest := math.Sqrt(max(dot(e1, e1), dot(e2, e2), dot(e3, e3)))
	if longest == 0 {
		return Rest{}
	}
	n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
	area2 := math.Sqrt(dot(n, n))
	l := math.Sqrt(dot(e1, e1))
	if area2 >= thinnest*longest*longest && l > 0 {
		return Rest{l, dot(e1, e2) / l, area2 / l}
	}
	// The sides of a sliver are lengthened to what the least height needs; the first corner's angle tells which two lie along the longest.
	l = max(l, thinnest*longest)
	return Rest{l, min(max(dot(e1, e2)/l, -longest), longest), thinnest * longest * longest / l}
}

func (r Rest) area() float64 { return r.L * r.Y / 2 }

// Problem is a set of triangles to lay out. It is not safe for concurrent use.
type Problem struct {
	tris   [][3]int32
	free   [][3]int32
	grad   [][3][2]float64 // per corner, how J changes with the corner's UV
	weight []float64       // the triangles' shares of the area
	area   float64
	solver *sceneuvsparse.Solver
	elems  []sceneuvsparse.Elem
	pull   [][6]float64
	worth  []float64
	newton bool // whether the next step is by the energy's own second derivatives
}

// New prepares to lay out tris, whose shapes are rests, over nv vertices, of which held, when it is not nil, marks those that keep their UVs. A triangle with an empty Rest does not count.
func New(nv int, tris [][3]int32, rests []Rest, held []bool) *Problem {
	p := &Problem{tris: tris, free: tris, grad: make([][3][2]float64, len(tris)), weight: make([]float64, len(tris)), elems: make([]sceneuvsparse.Elem, len(tris)), pull: make([][6]float64, len(tris)), worth: make([]float64, len(tris))}
	for _, r := range rests {
		p.area += r.area()
	}
	for t, r := range rests {
		if !(r.area() > 0) {
			continue
		}
		p.weight[t] = r.area() / p.area
		// The rows of the inverse of [L X; 0 Y] are how the second and third corners enter J.
		b, c := [2]float64{1 / r.L, -r.X / (r.L * r.Y)}, [2]float64{0, 1 / r.Y}
		p.grad[t] = [3][2]float64{{-b[0] - c[0], -b[1] - c[1]}, b, c}
	}
	if held != nil {
		p.free = make([][3]int32, len(tris))
		for t, tri := range tris {
			for k, v := range tri {
				if p.free[t][k] = v; held[v] {
					p.free[t][k] = -1
				}
			}
		}
	}
	p.solver = sceneuvsparse.NewSolver(nv, p.free)
	return p
}

// jacobian is J of triangle t, row by row.
func (p *Problem) jacobian(t int, uv [][2]float64) (a, b, c, d float64) {
	g, tri := &p.grad[t], p.tris[t]
	for k, v := range tri {
		q := uv[v]
		a += q[0] * g[k][0]
		b += q[0] * g[k][1]
		c += q[1] * g[k][0]
		d += q[1] * g[k][1]
	}
	return a, b, c, d
}

// Energy is the mean symmetric Dirichlet energy of uv over the area, 4 for UVs that keep every length, and infinite when a triangle is turned over or has no area.
func (p *Problem) Energy(uv [][2]float64) float64 {
	each(len(p.tris), func(lo, hi int) {
		for t := lo; t < hi; t++ {
			if p.weight[t] == 0 {
				p.worth[t] = 0
				continue
			}
			a, b, c, d := p.jacobian(t, uv)
			det := a*d - b*c
			if !(det > 0) {
				p.worth[t] = math.Inf(1)
				continue
			}
			p.worth[t] = p.weight[t] * (a*a + b*b + c*c + d*d) * (1 + 1/(det*det))
		}
	})
	sum := 0.0
	for _, e := range p.worth {
		sum += e
	}
	if math.IsNaN(sum) {
		return math.Inf(1)
	}
	return sum
}

// Minimize moves uv towards the least energy in at most steps steps and returns how many it took. It does nothing to UVs with a triangle turned over. watch, when it is not nil, sees the UVs after every step and stops the minimization by returning false. A further call carries on where the last one ended.
func (p *Problem) Minimize(uv [][2]float64, steps int, watch func(step int, uv [][2]float64) bool) int {
	n := len(uv)
	x := make([]float64, 2*n)
	rhs := make([]float64, 2*n)
	move := make([][2]float64, n)
	next := make([][2]float64, n)
	energy := p.Energy(uv)
	if math.IsInf(energy, 0) {
		return 0
	}
	for step := range steps {
		p.linearize(uv, p.newton)
		clear(rhs)
		for t, tri := range p.free {
			for k, v := range tri {
				if v >= 0 {
					rhs[2*v] -= p.pull[t][2*k]
					rhs[2*v+1] -= p.pull[t][2*k+1]
				}
			}
		}
		p.solver.Factor(p.elems)
		p.solver.Solve(rhs, x)
		slope := 0.0
		for v := range move {
			move[v] = [2]float64{x[2*v], x[2*v+1]}
			slope -= x[2*v]*rhs[2*v] + x[2*v+1]*rhs[2*v+1]
		}
		if !(slope < 0) {
			return step
		}
		length := min(1, 0.9*p.reach(uv, move))
		won := math.Inf(-1)
		for range 40 {
			for v := range next {
				next[v] = [2]float64{uv[v][0] + length*move[v][0], uv[v][1] + length*move[v][1]}
			}
			if e := p.Energy(next); e <= energy+1e-4*length*slope {
				won, energy = energy-e, e
				break
			}
			length /= 2
		}
		if won < 0 {
			return step
		}
		copy(uv, next)
		p.newton = won < nearing*energy
		if watch != nil && !watch(step, uv) {
			return step + 1
		}
		if won <= settled*energy {
			return step + 1
		}
	}
	return steps
}

// linearize fills elems with the quadratic's matrix and pull with the energy's gradient, per triangle.
func (p *Problem) linearize(uv [][2]float64, newton bool) {
	each(len(p.tris), func(lo, hi int) {
		for t := lo; t < hi; t++ {
			p.elems[t], p.pull[t] = sceneuvsparse.Elem{}, [6]float64{}
			if p.weight[t] == 0 {
				continue
			}
			a, b, c, d := p.jacobian(t, uv)
			// J is a turn scaled by q and a reflection scaled by r; its singular values are their sum and difference (s2 > 0, as no triangle is turned over).
			tc, ts := (a+d)/2, (c-b)/2
			rc, rs := (a-d)/2, (c+b)/2
			q, r := math.Hypot(tc, ts), math.Hypot(rc, rs)
			tc, ts = tc/q, ts/q
			if r > 1e-12*q {
				rc, rs = rc/r, rs/r
			} else {
				rc, rs = 1, 0
			}
			s1 := q + r
			s2 := (a*d - b*c) / s1
			i1, i2 := 1/(s1*s1*s1), 1/(s2*s2*s2)
			// The derivatives of s² + 1/s² at both.
			d1, d2 := 2*(s1-i1), 2*(s2-i2)
			g := &p.grad[t]
			w := p.weight[t]
			// project is how the six UVs of the triangle change J along the matrix (m0 m1; m2 m3).
			project := func(m0, m1, m2, m3 float64) (v [6]float64) {
				for k := range 3 {
					v[2*k] = m0*g[k][0] + m1*g[k][1]
					v[2*k+1] = m2*g[k][0] + m3*g[k][1]
				}
				return v
			}
			// Stretching J along either singular direction, and the shear between them, as matrices of length one.
			v1 := project((tc+rc)/2, (rs-ts)/2, (ts+rs)/2, (tc-rc)/2)
			v2 := project((tc-rc)/2, (-rs-ts)/2, (ts-rs)/2, (tc+rc)/2)
			pull := &p.pull[t]
			for i := range pull {
				pull[i] = w * (d1*v1[i] + d2*v2[i])
			}
			const half = math.Sqrt2 / 2
			turn := project(-ts*half, -tc*half, tc*half, -ts*half)
			flip := project(-rs*half, rc*half, rc*half, rs*half)
			e := &p.elems[t]
			hold := 0.0
			for k := range 3 {
				hold += g[k][0]*g[k][0] + g[k][1]*g[k][1]
			}
			at := 0
			if newton {
				h1, h2 := w*(2+6*i1/s1), w*(2+6*i2/s2)
				ht, hf := w*max((d1+d2)/(s1+s2), 0), w*(2+2*(s1*s1+s1*s2+s2*s2)*i1*i2)
				for i := range 6 {
					for j := range i + 1 {
						e[at] = h1*v1[i]*v1[j] + h2*v2[i]*v2[j] + ht*turn[i]*turn[j] + hf*flip[i]*flip[j]
						at++
					}
				}
			} else {
				// The weights that give the quadratic |W (J - turn)|² the energy's gradient, along both singular directions of the UVs, whose first is (uc, us).
				w1, w2 := 2*(1+s1)*(1+s1*s1)*i1, 2*(1+s2)*(1+s2*s2)*i2
				// 2 u1 u1ᵀ - 1 is the reflection part of J times its turn, transposed.
				uc, us := rc*tc-rs*ts, rs*tc+rc*ts
				m, k := w*(w1+w2)/2, w*(w1-w2)/2
				h00, h01, h11 := m+k*uc, k*us, m-k*uc
				for i := range 3 {
					for c := range 2 {
						for j := range i + 1 {
							gg := g[i][0]*g[j][0] + g[i][1]*g[j][1]
							if c == 0 {
								e[sceneuvsparse.At(2*i, 2*j)] = gg * h00
								if j < i {
									e[sceneuvsparse.At(2*i, 2*j+1)] = gg * h01
								}
							} else {
								e[sceneuvsparse.At(2*i+1, 2*j)] = gg * h01
								e[sceneuvsparse.At(2*i+1, 2*j+1)] = gg * h11
							}
						}
					}
				}
			}
			for i := range 6 {
				e[sceneuvsparse.At(i, i)] += anchor * w * hold
			}
		}
	})
}

// reach is how many times move can be added to uv before a triangle first has no area.
func (p *Problem) reach(uv, move [][2]float64) float64 {
	worth := p.worth
	each(len(p.tris), func(lo, hi int) {
		for t := lo; t < hi; t++ {
			worth[t] = math.Inf(1)
			if p.weight[t] == 0 {
				continue
			}
			i, j, k := p.tris[t][0], p.tris[t][1], p.tris[t][2]
			ax, ay, bx, by := uv[j][0]-uv[i][0], uv[j][1]-uv[i][1], uv[k][0]-uv[i][0], uv[k][1]-uv[i][1]
			cx, cy, dx, dy := move[j][0]-move[i][0], move[j][1]-move[i][1], move[k][0]-move[i][0], move[k][1]-move[i][1]
			worth[t] = firstRoot(cx*dy-cy*dx, ax*dy-ay*dx+cx*by-cy*bx, ax*by-ay*bx)
		}
	})
	least := math.Inf(1)
	for _, r := range worth {
		least = min(least, r)
	}
	return least
}

// firstRoot is the least positive x with a x² + b x + c = 0, for c > 0, or infinity.
func firstRoot(a, b, c float64) float64 {
	disc := b*b - 4*a*c
	if disc < 0 {
		return math.Inf(1)
	}
	// Of the two forms of each root, this one does not cancel.
	h := -(b + math.Copysign(math.Sqrt(disc), b)) / 2
	least := math.Inf(1)
	if h != 0 {
		if r := c / h; r > 0 {
			least = r
		}
	}
	if a != 0 {
		if r := h / a; r > 0 {
			least = min(least, r)
		}
	}
	return least
}

// Stretch is the L² texture stretch of uv (Sander, Snyder, Gortler and Hoppe 2001) freed of its scale: 1 for UVs that keep the shape, and more the more unevenly they resolve it.
func (p *Problem) Stretch(uv [][2]float64) float64 {
	sum, size := 0.0, 0.0
	for t := range p.tris {
		if p.weight[t] == 0 {
			continue
		}
		a, b, c, d := p.jacobian(t, uv)
		det := math.Abs(a*d - b*c)
		if det == 0 {
			return math.Inf(1)
		}
		sum += p.weight[t] * (a*a + b*b + c*c + d*d) / (2 * det * det)
		size += p.weight[t] * det
	}
	return math.Sqrt(sum * size)
}

// Area is the sum of the triangles' true areas.
func (p *Problem) Area() float64 { return p.area }

// Whole reports whether no triangle of uv is turned over or without an area.
func Whole(tris [][3]int32, uv [][2]float64) bool {
	for _, t := range tris {
		a, b, c := uv[t[0]], uv[t[1]], uv[t[2]]
		if !((b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]) > 0) {
			return false
		}
	}
	return true
}

// each calls f with runs of n triangles, in parallel when there are many.
func each(n int, f func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), (n+chunk-1)/chunk)
	if workers <= 1 {
		f(0, n)
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				lo := int(next.Add(chunk)) - chunk
				if lo >= n {
					return
				}
				f(lo, min(lo+chunk, n))
			}
		})
	}
	wg.Wait()
}
