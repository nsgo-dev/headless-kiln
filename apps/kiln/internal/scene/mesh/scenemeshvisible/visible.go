// Package scenemeshvisible decides which triangles of a model can be seen from where a player can be, for -visible-from on kiln mesh, kiln hlod and kiln lodgen: it rasterizes a cube map of triangle coverage from every viewpoint on the CPU and keeps the triangles that cover enough of one, or, for a ground plane, drops the faces turned down at or below it.
package scenemeshvisible

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
)

const (
	// DefaultResolution is the side in pixels of each cube face a viewpoint renders: about a third of a degree per pixel.
	DefaultResolution = 256
	// MaxResolution bounds Options.Resolution.
	MaxResolution = 2048
	// MaxGrow bounds Options.Grow.
	MaxGrow = 16
	// MaxViewpoints bounds Options.Eyes, each of which renders the whole model six times.
	MaxViewpoints = 50000
)

// depthTol is the share of a pixel's nearest depth a surface may lie behind it and still count as seen there, so coplanar and decal-offset faces are all kept and depth ties never decide.
const depthTol = 1e-4

// Tri is one triangle tested for visibility, in world space.
type Tri struct {
	P [3][3]float64
	// V are welded corner ids shared with the triangles around it, which Options.Grow walks.
	V [3]int32
	// Front and Back say which sides draw: the front, wound counter-clockwise, unless the material culls it, and the back too when it is double-sided.
	Front, Back bool
	// Occludes is whether the triangle hides what lies behind it: opaque, writing depth and not transmissive. Others are seen through, so they are tested but hide nothing.
	Occludes bool
}

// Options choose the viewpoints and how a triangle counts as seen.
type Options struct {
	// Eyes are the viewpoints, each of which sees in every direction.
	Eyes [][3]float64
	// Ground, when set, is the height of a plane no viewpoint is ever below: a triangle lying at or below it whose drawn sides all face down is never seen. With Eyes as well, a triangle is kept when either keeps it.
	Ground *float64
	// GroundAtBottom puts Ground at the lowest corner of the triangles.
	GroundAtBottom bool
	// Resolution is the side in pixels of each cube face; 0 means DefaultResolution.
	Resolution int
	// MinPixels is how many pixels a triangle must cover from one viewpoint to be kept; 0 means 1. A triangle smaller than a pixel counts one where its centre is not hidden.
	MinPixels int
	// Grow keeps, around every kept triangle, the triangles within this many rings of shared corners, so a face seen only between samples does not open a hole.
	Grow int
}

// Report counts what Keep kept and removed.
type Report struct {
	Viewpoints int `json:"viewpoints"`
	// Ground is the plane height the ground test used.
	Ground           *float64 `json:"ground,omitempty"`
	Resolution       int      `json:"resolution,omitempty"`
	KeptTriangles    int      `json:"keptTriangles"`
	RemovedTriangles int      `json:"removedTriangles"`
	// RemovedArea is the summed area of the removed triangles, in square metres.
	RemovedArea float64 `json:"removedArea"`
	// Unseen is set when no viewpoint sees any triangle; Keep then keeps them all, since an empty model is never what was meant.
	Unseen bool `json:"unseen,omitempty"`
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	switch {
	case o.Resolution < 0 || o.Resolution > MaxResolution:
		return fmt.Errorf("resolution must be between 1 and %d, got %d", MaxResolution, o.Resolution)
	case o.MinPixels < 0:
		return fmt.Errorf("minimum pixels must be at least 1, got %d", o.MinPixels)
	case o.Grow < 0 || o.Grow > MaxGrow:
		return fmt.Errorf("grow must be between 0 and %d rings, got %d", MaxGrow, o.Grow)
	case len(o.Eyes) > MaxViewpoints:
		return fmt.Errorf("%d viewpoints, more than %d", len(o.Eyes), MaxViewpoints)
	case len(o.Eyes) == 0 && o.Ground == nil && !o.GroundAtBottom:
		return errors.New("no viewpoints and no ground plane")
	}
	if o.Ground != nil && (math.IsNaN(*o.Ground) || math.IsInf(*o.Ground, 0)) {
		return fmt.Errorf("ground height must be finite, got %v", *o.Ground)
	}
	for _, e := range o.Eyes {
		for _, v := range e {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("viewpoint %v is not finite", e)
			}
		}
	}
	return nil
}

// Keep returns which of tris some viewpoint of o sees, and the report of it; when it sees none, it keeps them all and sets Report.Unseen. The result depends only on tris and o, never on the number of cores.
func Keep(ctx context.Context, tris []Tri, o Options) ([]bool, Report, error) {
	if err := o.Validate(); err != nil {
		return nil, Report{}, err
	}
	res := o.Resolution
	if res == 0 {
		res = DefaultResolution
	}
	minPx := max(1, o.MinPixels)
	rep := Report{Viewpoints: len(o.Eyes)}
	if len(o.Eyes) > 0 {
		rep.Resolution = res
	}
	keep := make([]bool, len(tris))
	if len(tris) == 0 {
		return keep, rep, nil
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range tris {
		for _, p := range tris[i].P {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
	}
	diag := math.Sqrt(sq(hi[0]-lo[0]) + sq(hi[1]-lo[1]) + sq(hi[2]-lo[2]))
	ground := o.Ground
	if o.GroundAtBottom {
		g := lo[1]
		ground = &g
	}
	if ground != nil {
		g := *ground
		rep.Ground = &g
		limit := g + 1e-6*max(diag, 1)
		for i := range tris {
			keep[i] = !underside(&tris[i], limit)
		}
	}
	if len(o.Eyes) > 0 {
		seen, err := seenFrom(ctx, tris, o.Eyes, res, minPx, diag)
		if err != nil {
			return nil, Report{}, err
		}
		for i, s := range seen {
			keep[i] = keep[i] || s
		}
	}
	if o.Grow > 0 {
		grow(tris, keep, o.Grow)
	}
	if !slices.Contains(keep, true) {
		rep.Unseen = true
		for i := range keep {
			keep[i] = true
		}
	}
	for i := range tris {
		if keep[i] {
			rep.KeptTriangles++
			continue
		}
		rep.RemovedTriangles++
		rep.RemovedArea += triArea(&tris[i])
	}
	rep.RemovedArea = math.Round(rep.RemovedArea*1e6) / 1e6
	return keep, rep, nil
}

// underside reports whether every drawn side of t faces down and every corner lies at or below limit, so no viewpoint above the plane sees it.
func underside(t *Tri, limit float64) bool {
	for _, p := range t.P {
		if p[1] > limit {
			return false
		}
	}
	ny := normal(t)[1]
	return (t.Front || t.Back) && (!t.Front || ny < 0) && (!t.Back || ny > 0)
}

// grow marks the triangles within rings of shared corners of a kept one, a ring at a time.
func grow(tris []Tri, keep []bool, rings int) {
	around := map[int32][]int{}
	for i := range tris {
		for _, v := range tris[i].V {
			around[v] = append(around[v], i)
		}
	}
	frontier := make([]int, 0, len(tris))
	for i, k := range keep {
		if k {
			frontier = append(frontier, i)
		}
	}
	for range rings {
		var next []int
		for _, i := range frontier {
			for _, v := range tris[i].V {
				for _, j := range around[v] {
					if !keep[j] {
						keep[j] = true
						next = append(next, j)
					}
				}
			}
		}
		if len(next) == 0 {
			return
		}
		frontier = next
	}
}

// cubeFace is one face of a viewpoint's cube map: the right, up and forward axes of its 90 degree view.
type cubeFace struct{ r, u, f [3]float64 }

var cubeFaces = [6]cubeFace{
	{r: [3]float64{0, 0, -1}, u: [3]float64{0, 1, 0}, f: [3]float64{1, 0, 0}},
	{r: [3]float64{0, 0, 1}, u: [3]float64{0, 1, 0}, f: [3]float64{-1, 0, 0}},
	{r: [3]float64{1, 0, 0}, u: [3]float64{0, 0, -1}, f: [3]float64{0, 1, 0}},
	{r: [3]float64{1, 0, 0}, u: [3]float64{0, 0, 1}, f: [3]float64{0, -1, 0}},
	{r: [3]float64{1, 0, 0}, u: [3]float64{0, 1, 0}, f: [3]float64{0, 0, 1}},
	{r: [3]float64{-1, 0, 0}, u: [3]float64{0, 1, 0}, f: [3]float64{0, 0, -1}},
}

// seenFrom renders every viewpoint's cube map and returns the triangles that cover at least minPx pixels of one. Workers take viewpoints in turn and their findings are joined by or, so the result is the same however many run.
func seenFrom(ctx context.Context, tris []Tri, eyes [][3]float64, res, minPx int, diag float64) ([]bool, error) {
	normals := make([][3]float64, len(tris))
	centres := make([][3]float64, len(tris))
	for i := range tris {
		normals[i] = normal(&tris[i])
		for a := range 3 {
			centres[i][a] = (tris[i].P[0][a] + tris[i].P[1][a] + tris[i].P[2][a]) / 3
		}
	}
	near := 1e-6 * max(diag, 1e-3)
	workers := min(runtime.GOMAXPROCS(0), len(eyes))
	seen := make([][]bool, workers)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			r := &raster{res: res, near: near, depth: make([]float64, res*res)}
			s := make([]bool, len(tris))
			counts := make([]int32, len(tris))
			drawn := make([]bool, len(tris))
			for ei := w; ei < len(eyes); ei += workers {
				if ctx.Err() != nil {
					return
				}
				e := eyes[ei]
				for i := range tris {
					t := &tris[i]
					d := normals[i][0]*(e[0]-t.P[0][0]) + normals[i][1]*(e[1]-t.P[0][1]) + normals[i][2]*(e[2]-t.P[0][2])
					drawn[i] = (d > 0 && t.Front) || (d < 0 && t.Back)
				}
				for fi := range cubeFaces {
					r.face(&cubeFaces[fi], e, tris, centres, drawn, s, counts)
				}
				for i, c := range counts {
					if c >= int32(minPx) {
						s[i] = true
					}
					counts[i] = 0
				}
			}
			seen[w] = s
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]bool, len(tris))
	for _, s := range seen {
		for i, v := range s {
			out[i] = out[i] || v
		}
	}
	return out, nil
}

// raster is one worker's cube face: its nearest inverse depth per pixel, 0 where nothing is drawn.
type raster struct {
	res   int
	near  float64
	depth []float64
}

// vert is a corner projected onto a face: pixel coordinates and inverse depth, which is linear across the screen.
type vert struct{ x, y, iz float64 }

// face renders one cube face from e: first the occluders' depth, then the coverage of every drawn triangle not seen yet, counting the pixels where it is not behind that depth.
func (r *raster) face(f *cubeFace, e [3]float64, tris []Tri, centres [][3]float64, drawn, seen []bool, counts []int32) {
	clear(r.depth)
	var cam [3][3]float64
	toCam := func(p [3]float64) [3]float64 {
		d := [3]float64{p[0] - e[0], p[1] - e[1], p[2] - e[2]}
		return [3]float64{dot(f.r, d), dot(f.u, d), dot(f.f, d)}
	}
	for i := range tris {
		if !drawn[i] || !tris[i].Occludes {
			continue
		}
		for k := range 3 {
			cam[k] = toCam(tris[i].P[k])
		}
		if outside(&cam, r.near) {
			continue
		}
		r.clipped(&cam, true)
	}
	for i := range tris {
		if !drawn[i] || seen[i] {
			continue
		}
		for k := range 3 {
			cam[k] = toCam(tris[i].P[k])
		}
		if outside(&cam, r.near) {
			continue
		}
		n := r.clipped(&cam, false)
		if n == 0 {
			n = r.centre(toCam(centres[i]))
		}
		counts[i] += int32(n)
	}
}

// outside reports whether the triangle in camera space lies wholly beyond one plane of the face's frustum.
func outside(c *[3][3]float64, near float64) bool {
	all := func(f func(p [3]float64) bool) bool { return f(c[0]) && f(c[1]) && f(c[2]) }
	return all(func(p [3]float64) bool { return p[2] < near }) ||
		all(func(p [3]float64) bool { return p[0] > p[2] }) ||
		all(func(p [3]float64) bool { return -p[0] > p[2] }) ||
		all(func(p [3]float64) bool { return p[1] > p[2] }) ||
		all(func(p [3]float64) bool { return -p[1] > p[2] })
}

// centre tests a triangle too small to cover a pixel centre at its own centre: it counts one pixel when the centre lies in this face and is not behind what the face shows there.
func (r *raster) centre(c [3]float64) int {
	if c[2] < r.near || math.Abs(c[0]) > c[2] || math.Abs(c[1]) > c[2] {
		return 0
	}
	v := r.project(c)
	x := min(r.res-1, max(0, int(v.x)))
	y := min(r.res-1, max(0, int(v.y)))
	if v.iz >= r.depth[y*r.res+x]*(1-depthTol) {
		return 1
	}
	return 0
}

func (r *raster) project(c [3]float64) vert {
	half := 0.5 * float64(r.res)
	return vert{x: (c[0]/c[2] + 1) * half, y: (1 - c[1]/c[2]) * half, iz: 1 / c[2]}
}

// clipped clips the triangle to the near plane, which leaves a triangle or a quad, and rasterizes it: writing depth, or counting the pixels it covers that are not behind it.
func (r *raster) clipped(c *[3][3]float64, write bool) int {
	var poly [4][3]float64
	n := 0
	for k := range 3 {
		a, b := c[k], c[(k+1)%3]
		ina, inb := a[2] >= r.near, b[2] >= r.near
		if ina {
			poly[n] = a
			n++
		}
		if ina != inb {
			// The neighbour sharing this edge walks it the other way; cutting it from its inside end in both keeps their cut points the same to the bit, so no crack opens between them.
			p, q := a, b
			if !ina {
				p, q = b, a
			}
			t := (r.near - p[2]) / (q[2] - p[2])
			poly[n] = [3]float64{p[0] + t*(q[0]-p[0]), p[1] + t*(q[1]-p[1]), r.near}
			n++
		}
	}
	if n < 3 {
		return 0
	}
	var vs [4]vert
	for k := range n {
		vs[k] = r.project(poly[k])
	}
	covered := 0
	for k := 1; k+1 < n; k++ {
		covered += r.tri(vs[0], vs[k], vs[k+1], write)
	}
	return covered
}

// tri rasterizes one projected triangle at pixel centres with a top-left fill rule, so pixels on an edge two triangles share belong to one of them.
func (r *raster) tri(a, b, c vert, write bool) int {
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if area == 0 || math.IsNaN(area) {
		return 0
	}
	if area < 0 {
		b, c = c, b
		area = -area
	}
	top := float64(r.res - 1)
	fx0 := math.Max(0, math.Floor(min(a.x, b.x, c.x)))
	fx1 := math.Min(top, math.Ceil(max(a.x, b.x, c.x)))
	fy0 := math.Max(0, math.Floor(min(a.y, b.y, c.y)))
	fy1 := math.Min(top, math.Ceil(max(a.y, b.y, c.y)))
	if fx0 > fx1 || fy0 > fy1 {
		return 0
	}
	x0, x1, y0, y1 := int(fx0), int(fx1), int(fy0), int(fy1)
	covered := 0
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		row := r.depth[y*r.res : (y+1)*r.res]
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			w0 := edge(b, c, px, py)
			w1 := edge(c, a, px, py)
			w2 := edge(a, b, px, py)
			if !inside(w0, b, c) || !inside(w1, c, a) || !inside(w2, a, b) {
				continue
			}
			iz := (w0*a.iz + w1*b.iz + w2*c.iz) / area
			if write {
				row[x] = math.Max(row[x], iz)
			} else if iz >= row[x]*(1-depthTol) {
				covered++
			}
		}
	}
	return covered
}

// edge is the signed area of p against edge a->b. It always evaluates the edge from the same end, negating for the other direction, so the two triangles sharing an edge get exactly opposite values and the fill rule hands every pixel centre on it to one of them, with no crack between.
func edge(a, b vert, px, py float64) float64 {
	if a.y > b.y || (a.y == b.y && a.x > b.x) {
		return -((a.x-b.x)*(py-b.y) - (a.y-b.y)*(px-b.x))
	}
	return (b.x-a.x)*(py-a.y) - (b.y-a.y)*(px-a.x)
}

// inside applies the fill rule to a pixel exactly on edge a->b: it belongs to the edge direction the rule picks, and the neighbouring triangle walks that edge the other way.
func inside(w float64, a, b vert) bool {
	if w != 0 {
		return w > 0
	}
	dx, dy := b.x-a.x, b.y-a.y
	return dy < 0 || (dy == 0 && dx > 0)
}

// normal is t's unnormalized front normal, the cross product of its edges.
func normal(t *Tri) [3]float64 {
	u := [3]float64{t.P[1][0] - t.P[0][0], t.P[1][1] - t.P[0][1], t.P[1][2] - t.P[0][2]}
	v := [3]float64{t.P[2][0] - t.P[0][0], t.P[2][1] - t.P[0][1], t.P[2][2] - t.P[0][2]}
	return [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
}

func triArea(t *Tri) float64 {
	n := normal(t)
	return 0.5 * math.Sqrt(sq(n[0])+sq(n[1])+sq(n[2]))
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func sq(v float64) float64 { return v * v }
