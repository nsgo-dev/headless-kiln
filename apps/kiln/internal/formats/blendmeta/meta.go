// Package blendmeta polygonizes Blender metaballs into the meshes Blender evaluates for them, so a converted .blend keeps its blobs.
//
// Each element adds stiffness × (1 − d²/r²)³ to the field within its radius r, d being the distance from the element's centre for a ball, from its segment for a capsule, its rectangle for a plane and its box for a cube, and from its centre in space scaled by its size for an ellipsoid; a negative element subtracts it. The surface is where the field equals the threshold. Polygonize samples the field on a lattice whose points sit at (k + ½) × resolution along each axis, turns every lattice cube the surface crosses into polygons by Bloomenthal's cube table (see table.go), splits polygons of more than four corners into quads and a triangle fanned from their first corner, and places each vertex on its lattice edge by two bisection steps and a linear interpolation between the last two points.
//
// It is written from the Blender manual, the published polygonizer and the meshes Blender 5.2 evaluates through its Python API, which the fixtures under formats/blend/testdata hold it to vertex for vertex and face for face; it shares no code with Blender.
package blendmeta

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Kind is an element's shape, numbered as Blender numbers it (MetaElem.type).
type Kind int

// Element kinds.
const (
	Ball      Kind = 0
	Capsule   Kind = 4
	Plane     Kind = 5
	Ellipsoid Kind = 6
	Cube      Kind = 7
)

// Element is one metaball element.
type Element struct {
	Kind Kind
	// Matrix takes the element's own space, centred on it and turned by its rotation, into the space the surface is polygonized in.
	Matrix    polymesh.Mat4
	Radius    float64
	Stiffness float64
	// Size is the half extent of a capsule (X), plane (X, Y) or cube, and the scale of an ellipsoid.
	Size     [3]float64
	Negative bool
}

// Mesh is a polygonized surface: its vertices and its faces, quads and triangles facing out.
type Mesh struct {
	Positions [][3]float64
	// FaceOffsets holds the first corner of each face and, last, the corner count.
	FaceOffsets []int32
	CornerVerts []int32
}

// MaxCells bounds the lattice cubes Polygonize samples: a metaball finer than that is refused rather than ground through.
const MaxCells = 1 << 25

// ErrTooFine is returned for a metaball whose lattice would hold more than MaxCells cubes.
var ErrTooFine = errors.New("the resolution is too fine for the metaball's size")

// element is an Element ready to sample: the inverse of its matrix and the lattice and space bounds of its reach.
type element struct {
	kind     Kind
	inv      polymesh.Mat4
	r2, s    float64
	size     [3]float64
	lo, hi   [3]int
	min, max [3]float64
}

// Polygonize returns the surface the elements make at threshold, sampled at resolution; a nil mesh when there is none.
func Polygonize(elems []Element, resolution, threshold float64) (*Mesh, error) {
	if !(resolution > 0) {
		return nil, fmt.Errorf("resolution %g is not positive", resolution)
	}
	var els []element
	var lo, hi [3]int
	found := false
	for _, e := range elems {
		m := e.Matrix
		size := [3]float64{math.Abs(e.Size[0]), math.Abs(e.Size[1]), math.Abs(e.Size[2])}
		ext := [3]float64{e.Radius, e.Radius, e.Radius}
		switch e.Kind {
		case Ball:
		case Capsule:
			ext[0] += size[0]
		case Plane:
			ext[0] += size[0]
			ext[1] += size[1]
		case Cube:
			for k := range 3 {
				ext[k] += size[k]
			}
		case Ellipsoid:
			m = m.Mul(polymesh.Scale(e.Size))
		default:
			return nil, fmt.Errorf("element type %d is not a ball, capsule, plane, ellipsoid or cube", e.Kind)
		}
		inv, ok := m.Inverse()
		if !ok || !(e.Radius > 0) || e.Stiffness == 0 {
			continue
		}
		el := element{kind: e.Kind, inv: inv, r2: e.Radius * e.Radius, s: e.Stiffness, size: size}
		if e.Negative {
			el.s = -el.s
		}
		el.min = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		el.max = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for c := range 8 {
			p := m.Point([3]float64{ext[0] * sign(c>>2), ext[1] * sign(c>>1), ext[2] * sign(c)})
			for k := range 3 {
				el.min[k], el.max[k] = min(el.min[k], p[k]), max(el.max[k], p[k])
			}
		}
		for k := range 3 {
			el.lo[k] = int(math.Floor(el.min[k]/resolution - 0.5))
			el.hi[k] = int(math.Ceil(el.max[k]/resolution - 0.5))
		}
		els = append(els, el)
		if el.s < 0 {
			continue
		}
		// Only positive elements raise the field, so the lattice covers their reach and a point more.
		for k := range 3 {
			if !found || el.lo[k]-1 < lo[k] {
				lo[k] = el.lo[k] - 1
			}
			if !found || el.hi[k]+1 > hi[k] {
				hi[k] = el.hi[k] + 1
			}
		}
		found = true
	}
	if !found {
		return nil, nil
	}
	cells := 1.0
	for k := range 3 {
		cells *= float64(hi[k] - lo[k])
	}
	if cells > MaxCells {
		return nil, ErrTooFine
	}
	p := &polygonizer{els: els, res: resolution, thr: threshold, lo: lo, hi: hi, verts: map[[4]int]int32{}, out: &Mesh{FaceOffsets: []int32{0}}}
	p.run()
	if len(p.out.CornerVerts) == 0 {
		return nil, nil
	}
	return p.out, nil
}

func sign(bit int) float64 {
	if bit&1 == 1 {
		return 1
	}
	return -1
}

type polygonizer struct {
	els    []element
	res    float64
	thr    float64
	lo, hi [3]int
	// verts maps a lattice edge, its lower point and the corner bit its other point differs in, to its vertex.
	verts map[[4]int]int32
	out   *Mesh
}

// contribution is what e adds to the field at p.
func (e *element) contribution(p [3]float64) float64 {
	l := e.inv.Point(p)
	switch e.kind {
	case Capsule:
		l[0] -= clamp(l[0], e.size[0])
	case Plane:
		l[0] -= clamp(l[0], e.size[0])
		l[1] -= clamp(l[1], e.size[1])
	case Cube:
		for k := range 3 {
			l[k] -= clamp(l[k], e.size[k])
		}
	}
	d2 := l[0]*l[0] + l[1]*l[1] + l[2]*l[2]
	if d2 >= e.r2 {
		return 0
	}
	u := 1 - d2/e.r2
	return e.s * u * u * u
}

func clamp(v, h float64) float64 { return max(-h, min(h, v)) }

// field is the field at p less the threshold: positive inside the surface.
func (p *polygonizer) field(at [3]float64) float64 {
	f := -p.thr
	for i := range p.els {
		e := &p.els[i]
		if at[0] < e.min[0] || at[0] > e.max[0] || at[1] < e.min[1] || at[1] > e.max[1] || at[2] < e.min[2] || at[2] > e.max[2] {
			continue
		}
		f += e.contribution(at)
	}
	return f
}

func (p *polygonizer) point(x, y, z int) [3]float64 {
	return [3]float64{(float64(x) + 0.5) * p.res, (float64(y) + 0.5) * p.res, (float64(z) + 0.5) * p.res}
}

// plane samples the field less the threshold at every lattice point of layer z.
func (p *polygonizer) plane(z int, vals []float64) {
	nx, ny := p.hi[0]-p.lo[0]+1, p.hi[1]-p.lo[1]+1
	for i := range vals[:nx*ny] {
		vals[i] = -p.thr
	}
	for i := range p.els {
		e := &p.els[i]
		if z < e.lo[2] || z > e.hi[2] {
			continue
		}
		for x := max(e.lo[0], p.lo[0]); x <= min(e.hi[0], p.hi[0]); x++ {
			for y := max(e.lo[1], p.lo[1]); y <= min(e.hi[1], p.hi[1]); y++ {
				vals[(x-p.lo[0])*ny+y-p.lo[1]] += e.contribution(p.point(x, y, z))
			}
		}
	}
}

func (p *polygonizer) run() {
	nx, ny := p.hi[0]-p.lo[0]+1, p.hi[1]-p.lo[1]+1
	below, above := make([]float64, nx*ny), make([]float64, nx*ny)
	p.plane(p.lo[2], below)
	var corner [8]float64
	var poly []int32
	for z := p.lo[2]; z < p.hi[2]; z++ {
		p.plane(z+1, above)
		for x := p.lo[0]; x < p.hi[0]; x++ {
			for y := p.lo[1]; y < p.hi[1]; y++ {
				cfg := 0
				for c := range 8 {
					vals := below
					if c&1 == 1 {
						vals = above
					}
					corner[c] = vals[(x+c>>2&1-p.lo[0])*ny+y+c>>1&1-p.lo[1]]
					if corner[c] <= 0 {
						cfg |= 1 << c
					}
				}
				for _, edges := range cubePolygons[cfg] {
					poly = poly[:0]
					for _, e := range edges {
						poly = append(poly, p.vertex(x, y, z, e, &corner))
					}
					p.emit(poly)
				}
			}
		}
		below, above = above, below
	}
}

// vertex returns the vertex on edge e of the cube at x, y, z, placing it the first time.
func (p *polygonizer) vertex(x, y, z, e int, corner *[8]float64) int32 {
	c0, c1 := edgeCorners[e][0], edgeCorners[e][1]
	x0, y0, z0 := x+c0>>2&1, y+c0>>1&1, z+c0&1
	key := [4]int{x0, y0, z0, c0 ^ c1}
	if v, ok := p.verts[key]; ok {
		return v
	}
	a, b := p.point(x0, y0, z0), p.point(x+c1>>2&1, y+c1>>1&1, z+c1&1)
	fa, fb := corner[c0], corner[c1]
	for range 2 {
		m := [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2}
		if fm := p.field(m); (fm > 0) == (fa > 0) {
			a, fa = m, fm
		} else {
			b, fb = m, fm
		}
	}
	t := fa / (fa - fb)
	v := int32(len(p.out.Positions))
	p.out.Positions = append(p.out.Positions, [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t})
	p.verts[key] = v
	return v
}

// emit adds a cube polygon as quads fanned from its first corner, then a triangle when a corner is left, each wound the other way round so it faces out.
func (p *polygonizer) emit(v []int32) {
	n := len(v)
	i := 1
	for ; i+2 < n; i += 2 {
		p.out.CornerVerts = append(p.out.CornerVerts, v[0], v[i+2], v[i+1], v[i])
		p.out.FaceOffsets = append(p.out.FaceOffsets, int32(len(p.out.CornerVerts)))
	}
	if i+1 == n-1 {
		p.out.CornerVerts = append(p.out.CornerVerts, v[0], v[i+1], v[i])
		p.out.FaceOffsets = append(p.out.FaceOffsets, int32(len(p.out.CornerVerts)))
	}
}
