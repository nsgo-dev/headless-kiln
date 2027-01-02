package vdb

import "math"

// Distances turns field, which changes sign at a surface and is negative inside it, into the distance from that surface, negative inside, up to far from it on both sides and far beyond. The surface stays where field crosses zero between neighbouring cells. field is a grid of dims cells of the edge length cell, x fastest.
//
// It starts with the cells beside the surface, each as far from it as from the plane through the crossings around it, and carries the distance outwards by fast sweeping (Zhao, "A fast sweeping method for Eikonal equations", 2005).
func Distances(field []float32, dims [3]int, cell, far float64) {
	step := [3]int{1, dims[0], dims[0] * dims[1]}
	h, most := float32(cell), float32(far)
	dist := make([]float32, len(field))
	beside := make([]bool, len(field))
	at := func(i int) [3]int { return [3]int{i % dims[0], i / dims[0] % dims[1], i / step[2]} }
	for i, v := range field {
		p := at(i)
		sum := 0.0
		for c := range 3 {
			near := math.Inf(1)
			for _, d := range [2]int{-1, 1} {
				if q := p[c] + d; q < 0 || q >= dims[c] {
					continue
				}
				w := field[i+d*step[c]]
				if (v < 0) == (w < 0) {
					continue
				}
				a, b := math.Abs(float64(v)), math.Abs(float64(w))
				near = min(near, a/(a+b)*cell)
			}
			if !math.IsInf(near, 1) {
				beside[i] = true
				sum += 1 / max(near*near, 1e-12*cell*cell)
			}
		}
		dist[i] = most
		if beside[i] {
			dist[i] = float32(1 / math.Sqrt(sum))
		}
	}
	for s := range 8 {
		var from, end, by [3]int
		for c := range 3 {
			from[c], end[c], by[c] = 0, dims[c], 1
			if s>>c&1 != 0 {
				from[c], end[c], by[c] = dims[c]-1, -1, -1
			}
		}
		for z := from[2]; z != end[2]; z += by[2] {
			for y := from[1]; y != end[1]; y += by[1] {
				for x := from[0]; x != end[0]; x += by[0] {
					i := x + y*step[1] + z*step[2]
					if beside[i] {
						continue
					}
					a, b, c := most, most, most
					if x > 0 {
						a = dist[i-1]
					}
					if x < dims[0]-1 {
						a = min(a, dist[i+1])
					}
					if y > 0 {
						b = dist[i-step[1]]
					}
					if y < dims[1]-1 {
						b = min(b, dist[i+step[1]])
					}
					if z > 0 {
						c = dist[i-step[2]]
					}
					if z < dims[2]-1 {
						c = min(c, dist[i+step[2]])
					}
					if a+h < most || b+h < most || c+h < most {
						dist[i] = min(dist[i], onward(a, b, c, h))
					}
				}
			}
		}
	}
	for i, d := range dist {
		if field[i] < 0 {
			d = -d
		}
		field[i] = d
	}
}

// onward is the distance of a cell from a surface whose nearest neighbours along the three axes are a, b and c from it: where the distance grows by h a cell.
func onward(a, b, c, h float32) float32 {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	u := a + h
	if u <= b {
		return u
	}
	u = (a + b + sqrt(2*h*h-(a-b)*(a-b))) / 2
	if u <= c {
		return u
	}
	s := a + b + c
	return (s + sqrt(s*s-3*(a*a+b*b+c*c-h*h))) / 3
}

func sqrt(x float32) float32 { return float32(math.Sqrt(float64(max(x, 0)))) }
