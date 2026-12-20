package footprint

import "math"

// raster is a top-down bitmap of the ground plane: sample (i, j) is the square of side step whose lower corner is (x0 + i*step, z0 + j*step).
type raster struct {
	x0, z0, step float64
	w, h         int
	on           []bool
	// wall marks the samples the edges of the drawn triangles pass through: they cover no area themselves, but close the outlines fillHoles fills.
	wall []bool
}

func newRaster(x0, z0, step float64, w, h int) *raster {
	return &raster{x0: x0, z0: z0, step: step, w: w, h: h, on: make([]bool, w*h), wall: make([]bool, w*h)}
}

// center returns the ground point at the centre of sample (i, j).
func (r *raster) center(i, j int) (x, z float64) {
	return r.x0 + (float64(i)+0.5)*r.step, r.z0 + (float64(j)+0.5)*r.step
}

// at reports whether the sample holding the ground point (x, z) is on; points off the raster are off.
func (r *raster) at(x, z float64) bool {
	i, j := int(math.Floor((x-r.x0)/r.step)), int(math.Floor((z-r.z0)/r.step))
	if i < 0 || j < 0 || i >= r.w || j >= r.h {
		return false
	}
	return r.on[j*r.w+i]
}

func (r *raster) set(i, j int) {
	if i >= 0 && j >= 0 && i < r.w && j < r.h {
		r.on[j*r.w+i] = true
	}
}

// fillTriangle turns on the samples whose centres lie in the ground triangle a, b, c, of either winding, and marks as wall every sample its edges pass through, so a vertical wall, which covers no area seen from above, still closes the outline of a room.
func (r *raster) fillTriangle(a, b, c [2]float64) {
	minX, maxX := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
	minZ, maxZ := min(a[1], b[1], c[1]), max(a[1], b[1], c[1])
	i0, i1 := int(math.Floor((minX-r.x0)/r.step)), int(math.Floor((maxX-r.x0)/r.step))
	j0, j1 := int(math.Floor((minZ-r.z0)/r.step)), int(math.Floor((maxZ-r.z0)/r.step))
	area := edge(a, b, c)
	if math.Abs(area) > 1e-12 {
		for j := max(j0, 0); j <= min(j1, r.h-1); j++ {
			for i := max(i0, 0); i <= min(i1, r.w-1); i++ {
				x, z := r.center(i, j)
				p := [2]float64{x, z}
				w0, w1, w2 := edge(b, c, p), edge(c, a, p), edge(a, b, p)
				if area < 0 {
					w0, w1, w2 = -w0, -w1, -w2
				}
				if w0 >= 0 && w1 >= 0 && w2 >= 0 {
					r.set(i, j)
				}
			}
		}
	}
	r.line(a, b)
	r.line(b, c)
	r.line(c, a)
}

// line marks as wall every sample the segment from a to b passes through, stepping half a sample at a time.
func (r *raster) line(a, b [2]float64) {
	n := int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1])/(r.step/2))) + 1
	for k := 0; k <= n; k++ {
		t := float64(k) / float64(n)
		x, z := a[0]+(b[0]-a[0])*t, a[1]+(b[1]-a[1])*t
		i, j := int(math.Floor((x-r.x0)/r.step)), int(math.Floor((z-r.z0)/r.step))
		if i >= 0 && j >= 0 && i < r.w && j < r.h {
			r.wall[j*r.w+i] = true
		}
	}
}

func edge(a, b, p [2]float64) float64 {
	return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
}

// fillHoles turns on every off sample that no path of off samples outside the walls, stepping between edge neighbours, joins to the raster's border: the inside of a building whose walls stand on no floor, as seen from above.
func (r *raster) fillHoles() {
	outside := make([]bool, len(r.on))
	var stack []int
	push := func(i, j int) {
		if i < 0 || j < 0 || i >= r.w || j >= r.h {
			return
		}
		k := j*r.w + i
		if !r.on[k] && !r.wall[k] && !outside[k] {
			outside[k] = true
			stack = append(stack, k)
		}
	}
	for i := range r.w {
		push(i, 0)
		push(i, r.h-1)
	}
	for j := range r.h {
		push(0, j)
		push(r.w-1, j)
	}
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		i, j := k%r.w, k/r.w
		push(i+1, j)
		push(i-1, j)
		push(i, j+1)
		push(i, j-1)
	}
	for k := range r.on {
		if !outside[k] && !r.wall[k] {
			r.on[k] = true
		}
	}
}

// clipBelow returns the part of triangle t at or below height y, as a convex polygon projected onto the ground (X, Z), and nil when none of it is.
func clipBelow(t [3][3]float64, y float64) [][2]float64 {
	var out [][2]float64
	for k := range 3 {
		a, b := t[k], t[(k+1)%3]
		ain, bin := a[1] <= y, b[1] <= y
		if ain {
			out = append(out, [2]float64{a[0], a[2]})
		}
		if ain != bin {
			s := (y - a[1]) / (b[1] - a[1])
			out = append(out, [2]float64{a[0] + (b[0]-a[0])*s, a[2] + (b[2]-a[2])*s})
		}
	}
	return out
}

// groundPolygons projects tris onto the ground, keeping only what lies at or below cut when below is set.
func groundPolygons(tris [][3][3]float64, below bool, cut float64) [][][2]float64 {
	out := make([][][2]float64, 0, len(tris))
	for _, t := range tris {
		if !below {
			out = append(out, [][2]float64{{t[0][0], t[0][2]}, {t[1][0], t[1][2]}, {t[2][0], t[2][2]}})
			continue
		}
		if p := clipBelow(t, cut); len(p) >= 2 {
			out = append(out, p)
		}
	}
	return out
}

// polygonBounds returns the ground bounds of polys; ok is false when there are none.
func polygonBounds(polys [][][2]float64) (minX, minZ, maxX, maxZ float64, ok bool) {
	minX, minZ, maxX, maxZ = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range polys {
		for _, v := range p {
			minX, maxX = min(minX, v[0]), max(maxX, v[0])
			minZ, maxZ = min(minZ, v[1]), max(maxZ, v[1])
		}
	}
	return minX, minZ, maxX, maxZ, len(polys) > 0
}

// draw fills every polygon into r, fanning each from its first corner; a two-corner polygon, a triangle cut to an edge, draws as its line.
func (r *raster) draw(polys [][][2]float64) {
	for _, p := range polys {
		if len(p) == 2 {
			r.line(p[0], p[1])
			continue
		}
		for k := 1; k+1 < len(p); k++ {
			r.fillTriangle(p[0], p[k], p[k+1])
		}
	}
}
