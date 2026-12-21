package scenevfx

import (
	"fmt"
	"math"
)

// bakeMeshCollider holds static collider triangles bucketed in a uniform grid over their bounds.
type bakeMeshCollider struct {
	tris    [][3][3]float64
	normals [][3]float64
	lo      [3]float64
	cell    [3]float64
	res     [3]int
	cells   [][]int32
	stamp   []uint32
	pass    uint32
}

func newBakeMeshCollider(tris [][3][3]float64) (*bakeMeshCollider, error) {
	if len(tris) == 0 {
		return nil, nil
	}
	m := &bakeMeshCollider{}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, t := range tris {
		for _, v := range t {
			if !finite3(v) {
				return nil, fmt.Errorf("scene: particle bake collider triangle %d is not finite", i)
			}
		}
		n := crossVec3F64(subVec3F64(t[1], t[0]), subVec3F64(t[2], t[0]))
		l := lenVec3F64(n)
		if l < 1e-14 {
			continue
		}
		m.tris = append(m.tris, t)
		m.normals = append(m.normals, scaleVec3F64(n, 1/l))
		for _, v := range t {
			for k := range 3 {
				lo[k] = math.Min(lo[k], v[k])
				hi[k] = math.Max(hi[k], v[k])
			}
		}
	}
	if len(m.tris) == 0 {
		return nil, nil
	}
	per := max(1, min(64, int(math.Ceil(math.Cbrt(float64(len(m.tris)))))))
	for k := range 3 {
		span := hi[k] - lo[k]
		m.res[k] = per
		if span < 1e-9 {
			m.res[k] = 1
			span = 1e-9
		}
		m.cell[k] = span / float64(m.res[k])
	}
	m.lo = lo
	m.cells = make([][]int32, m.res[0]*m.res[1]*m.res[2])
	for i, t := range m.tris {
		tlo, thi := t[0], t[0]
		for _, v := range t[1:] {
			for k := range 3 {
				tlo[k] = math.Min(tlo[k], v[k])
				thi[k] = math.Max(thi[k], v[k])
			}
		}
		a, b := m.cellRange(tlo, thi)
		for x := a[0]; x <= b[0]; x++ {
			for y := a[1]; y <= b[1]; y++ {
				for z := a[2]; z <= b[2]; z++ {
					c := (x*m.res[1]+y)*m.res[2] + z
					m.cells[c] = append(m.cells[c], int32(i))
				}
			}
		}
	}
	m.stamp = make([]uint32, len(m.tris))
	return m, nil
}

// cellRange is the inclusive grid cell range covering the box lo..hi, clamped to the grid.
func (m *bakeMeshCollider) cellRange(lo, hi [3]float64) ([3]int, [3]int) {
	var a, b [3]int
	for k := range 3 {
		a[k] = min(m.res[k]-1, max(0, int(math.Floor((lo[k]-m.lo[k])/m.cell[k]))))
		b[k] = min(m.res[k]-1, max(0, int(math.Floor((hi[k]-m.lo[k])/m.cell[k]))))
	}
	return a, b
}

// firstHit is the first point where the segment from p0 to p1 crosses a triangle, as a fraction of the segment and a point, with that triangle's normal turned toward p0.
func (m *bakeMeshCollider) firstHit(p0, p1 [3]float64) (float64, [3]float64, [3]float64, bool) {
	const pad = 1e-6
	lo, hi := p0, p0
	for k := range 3 {
		lo[k] = math.Min(p0[k], p1[k]) - pad
		hi[k] = math.Max(p0[k], p1[k]) + pad
		if hi[k] < m.lo[k] || lo[k] > m.lo[k]+m.cell[k]*float64(m.res[k]) {
			return 0, [3]float64{}, [3]float64{}, false
		}
	}
	m.pass++
	if m.pass == 0 {
		clear(m.stamp)
		m.pass = 1
	}
	dir := subVec3F64(p1, p0)
	best, bestTri := math.Inf(1), -1
	a, b := m.cellRange(lo, hi)
	for x := a[0]; x <= b[0]; x++ {
		for y := a[1]; y <= b[1]; y++ {
			for z := a[2]; z <= b[2]; z++ {
				for _, ti := range m.cells[(x*m.res[1]+y)*m.res[2]+z] {
					if m.stamp[ti] == m.pass {
						continue
					}
					m.stamp[ti] = m.pass
					if t, ok := segmentTriangle(p0, dir, m.tris[ti]); ok && t < best {
						best, bestTri = t, int(ti)
					}
				}
			}
		}
	}
	if bestTri < 0 {
		return 0, [3]float64{}, [3]float64{}, false
	}
	n := m.normals[bestTri]
	if n[0]*dir[0]+n[1]*dir[1]+n[2]*dir[2] > 0 {
		n = scaleVec3F64(n, -1)
	}
	return best, addVec3F64(p0, scaleVec3F64(dir, best)), n, true
}

// segmentTriangle is Moller-Trumbore's intersection of p0 + t*dir, t in [0, 1], with triangle tri, edges included.
func segmentTriangle(p0, dir [3]float64, tri [3][3]float64) (float64, bool) {
	e1 := subVec3F64(tri[1], tri[0])
	e2 := subVec3F64(tri[2], tri[0])
	pv := crossVec3F64(dir, e2)
	det := e1[0]*pv[0] + e1[1]*pv[1] + e1[2]*pv[2]
	if math.Abs(det) <= 1e-12*lenVec3F64(dir)*lenVec3F64(e1)*lenVec3F64(e2) {
		return 0, false
	}
	inv := 1 / det
	tv := subVec3F64(p0, tri[0])
	u := (tv[0]*pv[0] + tv[1]*pv[1] + tv[2]*pv[2]) * inv
	if u < -1e-9 || u > 1+1e-9 {
		return 0, false
	}
	qv := crossVec3F64(tv, e1)
	v := (dir[0]*qv[0] + dir[1]*qv[1] + dir[2]*qv[2]) * inv
	if v < -1e-9 || u+v > 1+1e-9 {
		return 0, false
	}
	t := (e2[0]*qv[0] + e2[1]*qv[1] + e2[2]*qv[2]) * inv
	if t < 0 || t > 1 {
		return 0, false
	}
	return t, true
}
