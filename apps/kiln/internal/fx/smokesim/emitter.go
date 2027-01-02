package smokesim

import (
	"math"
	"slices"
)

// voxelize returns the fraction of each cell e fills: from 3x3x3 samples per cell for the analytic shapes, and from exact inside spans along x of 2x2 rays per cell row for a mesh, found by crossing parity, and then only as deep as skin whole cells below its surface, or all of it at 0. The coverage could be a fluid3d SourceMask, but emit writes the grids itself (see emit).
func (s *Sim) voxelize(e Emitter, skin int) []float64 {
	cov := make([]float64, s.NX*s.NY*s.NZ)
	size := s.Size()
	// toGrid maps metres in the domain's frame to cells from its corner.
	toGrid := func(p [3]float64) [3]float64 {
		return [3]float64{(p[0] + size[0]/2) / s.DX, p[1] / s.DX, (p[2] + size[2]/2) / s.DX}
	}
	c := toGrid(e.Center)
	if e.Shape == ShapeMesh {
		s.voxelizeMesh(e, toGrid, cov)
		if skin > 0 {
			s.hollow(cov, skin)
		}
		return cov
	}
	half := [3]float64{e.Size[0] / 2 / s.DX, e.Size[1] / 2 / s.DX, e.Size[2] / 2 / s.DX}
	switch e.Shape {
	case ShapeSphere:
		half = [3]float64{half[0], half[0], half[0]}
	case ShapePlane:
		half[1] = 0.5
	}
	inside := func(x, y, z float64) bool {
		dx, dy, dz := x-c[0], y-c[1], z-c[2]
		if e.Shape == ShapeSphere {
			return dx*dx+dy*dy+dz*dz <= half[0]*half[0]
		}
		if e.Shape == ShapeDisc {
			return math.Abs(dy) <= half[1] && math.Hypot(dx/half[0], dz/half[2]) <= 1
		}
		return math.Abs(dx) <= half[0] && math.Abs(dy) <= half[1] && math.Abs(dz) <= half[2]
	}
	lo := [3]int{}
	hi := [3]int{s.NX, s.NY, s.NZ}
	for a := range 3 {
		lo[a] = max(lo[a], int(math.Floor(c[a]-half[a]))-1)
		hi[a] = min(hi[a], int(math.Ceil(c[a]+half[a]))+1)
	}
	for k := lo[2]; k < hi[2]; k++ {
		for j := lo[1]; j < hi[1]; j++ {
			for i := lo[0]; i < hi[0]; i++ {
				n := 0
				for sk := range 3 {
					for sj := range 3 {
						for si := range 3 {
							if inside(float64(i)+(float64(si)+0.5)/3, float64(j)+(float64(sj)+0.5)/3, float64(k)+(float64(sk)+0.5)/3) {
								n++
							}
						}
					}
				}
				cov[s.Cell(i, j, k)] = float64(n) / 27
			}
		}
	}
	return cov
}

func (s *Sim) voxelizeMesh(e Emitter, toGrid func([3]float64) [3]float64, cov []float64) {
	m := e.Mesh
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range m.Verts {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
		}
	}
	longest := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	scale := 1.0
	if longest > 0 {
		scale = max(e.Size[0], e.Size[1], e.Size[2]) / longest
	}
	verts := make([][3]float64, len(m.Verts))
	for i, v := range m.Verts {
		var p [3]float64
		for a := range 3 {
			p[a] = (v[a]-(lo[a]+hi[a])/2)*scale + e.Center[a]
		}
		verts[i] = toGrid(p)
	}
	var hits []float64
	// Sub-row offsets avoid the exact vertex and edge lines of axis-aligned meshes.
	offs := [2]float64{0.2500137, 0.7500211}
	for k := range s.NZ {
		for j := range s.NY {
			for _, oz := range offs {
				for _, oy := range offs {
					y, z := float64(j)+oy, float64(k)+oz
					hits = hits[:0]
					for _, t := range m.Tris {
						if x, ok := crossX(verts[t[0]], verts[t[1]], verts[t[2]], y, z); ok {
							hits = append(hits, x)
						}
					}
					slices.Sort(hits)
					for h := 0; h+1 < len(hits); h += 2 {
						a, b := max(hits[h], 0), min(hits[h+1], float64(s.NX))
						for i := max(int(a), 0); i < s.NX && float64(i) < b; i++ {
							span := min(b, float64(i+1)) - max(a, float64(i))
							if span > 0 {
								cov[s.Cell(i, j, k)] += span / 4
							}
						}
					}
				}
			}
		}
	}
}

// crossX returns the x at which the ray along x through (y, z) crosses triangle (a, b, c).
func crossX(a, b, c [3]float64, y, z float64) (float64, bool) {
	d := (b[1]-a[1])*(c[2]-a[2]) - (c[1]-a[1])*(b[2]-a[2])
	if d == 0 {
		return 0, false
	}
	u := ((y-a[1])*(c[2]-a[2]) - (c[1]-a[1])*(z-a[2])) / d
	v := ((b[1]-a[1])*(z-a[2]) - (y-a[1])*(b[2]-a[2])) / d
	if u < 0 || v < 0 || u+v > 1 {
		return 0, false
	}
	return a[0] + u*(b[0]-a[0]) + v*(c[0]-a[0]), true
}

// hollow empties the cells of cov deeper than deep cells inside, counting steps across faces.
func (s *Sim) hollow(cov []float64, deep int) {
	const inner = math.MaxInt32
	from := make([]int, len(cov))
	var edge []int
	for c, v := range cov {
		if from[c] = inner; v < 1 {
			from[c], edge = 0, append(edge, c)
		}
	}
	for d := 1; d <= deep; d++ {
		var next []int
		for _, c := range edge {
			i, j, k := c%s.NX, c/s.NX%s.NY, c/(s.NX*s.NY)
			for _, n := range [6][3]int{{i - 1, j, k}, {i + 1, j, k}, {i, j - 1, k}, {i, j + 1, k}, {i, j, k - 1}, {i, j, k + 1}} {
				if n[0] < 0 || n[1] < 0 || n[2] < 0 || n[0] >= s.NX || n[1] >= s.NY || n[2] >= s.NZ {
					continue
				}
				if c := s.Cell(n[0], n[1], n[2]); from[c] == inner {
					from[c], next = d, append(next, c)
				}
			}
		}
		edge = next
	}
	for c, d := range from {
		if d == inner {
			cov[c] = 0
		}
	}
}
