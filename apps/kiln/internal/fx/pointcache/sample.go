package pointcache

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// Mode is where points are placed.
type Mode string

const (
	// Surface places points on the triangles, as many per unit of area everywhere.
	Surface Mode = "surface"
	// Volume places points inside the closed mesh, as many per unit of volume everywhere.
	Volume Mode = "volume"
	// Vertex places one point on each vertex a triangle uses.
	Vertex Mode = "vertex"
)

// Modes lists the modes in the order kiln pcache documents them.
var Modes = []Mode{Surface, Volume, Vertex}

const (
	// MaxPoints bounds Options.Points: a 2048x2048 point texture.
	MaxPoints = 2048 * 2048
	// MaxUniformPoints bounds Options.Points with Uniform, which keeps five candidates for every point it returns.
	MaxUniformPoints = 1 << 20
	// uniformCandidates is how many random candidates Uniform draws for every point it keeps, the ratio Yuksel's sample elimination recommends.
	uniformCandidates = 5
)

// Options configures Sample.
type Options struct {
	Mode Mode
	// Points is the exact number of points to return. In Vertex mode 0 keeps every vertex and a smaller count keeps a seeded subset.
	Points int
	// Seed seeds every random draw; the same mesh, options and seed return the same points.
	Seed int64
	// Uniform relaxes Surface and Volume points into blue noise: it draws five times as many candidates and removes the most crowded until Points remain (Yuksel, "Sample Elimination for Generating Poisson Disk Sample Sets", 2015).
	Uniform bool
}

// Cloud is the sampled points with every attribute, one value per point in each slice.
type Cloud struct {
	Positions [][3]float32
	Normals   [][3]float32
	// Colors are the interpolated linear vertex colours.
	Colors [][4]float32
	UVs    [][2]float32
	// Albedo is the base colour factor times the base colour texture at each point's UV, linear.
	Albedo [][4]float32
	// Tris holds the triangle of Mesh.Tris each point lies on; for Volume points the triangle of the nearest surface point, whose attributes the point takes, and for Vertex points the first triangle that uses the vertex.
	Tris []int32
	// Min and Max bound Positions.
	Min, Max [3]float32
	// Volume is the estimated volume of the mesh in Volume mode, from the share of random points that landed inside its box.
	Volume float64
}

// Len is the number of points.
func (c *Cloud) Len() int { return len(c.Positions) }

func newRand(seed int64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), 0x9e3779b97f4a7c15))
}

// Sample places points on, in or at the vertices of m as o says.
func Sample(m *Mesh, o Options) (*Cloud, error) {
	if m == nil || len(m.Tris) == 0 {
		return nil, fmt.Errorf("pointcache: the mesh has no triangles")
	}
	if o.Points < 0 || o.Points > MaxPoints {
		return nil, fmt.Errorf("pointcache: points must lie in 1..%d, got %d", MaxPoints, o.Points)
	}
	if o.Uniform && o.Points > MaxUniformPoints {
		return nil, fmt.Errorf("pointcache: uniform sampling takes at most %d points, got %d", MaxUniformPoints, o.Points)
	}
	if o.Mode != Vertex && o.Points == 0 {
		return nil, fmt.Errorf("pointcache: %s sampling needs at least one point", o.Mode)
	}
	rng := newRand(o.Seed)
	c := &Cloud{}
	switch o.Mode {
	case Surface:
		sampleSurface(m, o, rng, c)
	case Volume:
		if err := sampleVolume(m, o, rng, c); err != nil {
			return nil, err
		}
	case Vertex:
		if err := sampleVertices(m, o, rng, c); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("pointcache: unknown mode %q", o.Mode)
	}
	c.bound()
	return c, nil
}

// candidate is a point before its attributes are evaluated: the triangle it takes them from and the weights there.
type candidate struct {
	pos [3]float64
	tri int32
	w   [3]float64
}

func sampleSurface(m *Mesh, o Options, rng *rand.Rand, c *Cloud) {
	cdf := make([]float64, len(m.Tris))
	var total float64
	for i, t := range m.Tris {
		total += m.triArea(t)
		cdf[i] = total
	}
	n := o.Points
	if o.Uniform {
		n *= uniformCandidates
	}
	cands := make([]candidate, n)
	for i := range cands {
		ti := sort.SearchFloat64s(cdf, rng.Float64()*total)
		ti = min(ti, len(m.Tris)-1)
		r1 := math.Sqrt(rng.Float64())
		r2 := rng.Float64()
		w := [3]float64{1 - r1, r1 * (1 - r2), r1 * r2}
		cands[i] = candidate{pos: m.at(ti, w), tri: int32(ti), w: w}
	}
	if o.Uniform {
		// The largest radius N points can keep from each other on area A, packed hexagonally.
		rmax := math.Sqrt(total / (2 * math.Sqrt(3) * float64(o.Points)))
		cands = eliminate(cands, o.Points, rmax)
	}
	c.fill(m, cands)
}

func sampleVolume(m *Mesh, o Options, rng *rand.Rand, c *Cloud) error {
	tris := make([][3][3]float64, len(m.Tris))
	for i, t := range m.Tris {
		tris[i] = [3][3]float64{m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]}
	}
	bvh := scenecore8.NewSurfaceBVH(tris)
	wn := scenemesh.NewWindingBVH(bvh)
	lo, hi := m.Bounds()
	size := sub(hi, lo)
	box := size[0] * size[1] * size[2]
	if !(box > 0) {
		return fmt.Errorf("pointcache: the mesh is flat and has no volume to fill")
	}
	n := o.Points
	if o.Uniform {
		n *= uniformCandidates
	}
	// A mesh that fills less than a thousandth of its box, or none of it because it is open, stops the search.
	maxTries := 1000*n + 1_000_000
	cands := make([]candidate, 0, n)
	tries := 0
	for len(cands) < n {
		if tries >= maxTries || (tries >= 1_000_000 && len(cands) == 0) {
			return fmt.Errorf("pointcache: %d of %d random points in the mesh's box fell inside it; volume sampling needs a closed mesh", len(cands), tries)
		}
		tries++
		p := [3]float64{lo[0] + rng.Float64()*size[0], lo[1] + rng.Float64()*size[1], lo[2] + rng.Float64()*size[2]}
		if math.Abs(wn.Eval(p)) < 0.5 {
			continue
		}
		cands = append(cands, candidate{pos: p})
	}
	c.Volume = box * float64(len(cands)) / float64(tries)
	if o.Uniform {
		// The largest radius N points can keep from each other in volume V, packed face-centred cubic.
		rmax := math.Cbrt(c.Volume / (4 * math.Sqrt2 * float64(o.Points)))
		cands = eliminate(cands, o.Points, rmax)
	}
	for i := range cands {
		ti, _ := bvh.ClosestWithin(cands[i].pos, nil, math.Inf(1))
		t := &bvh.Tris[ti]
		_, u, v := scenecore4.ClosestPointOnTri(cands[i].pos, t[0], t[1], t[2])
		cands[i].tri, cands[i].w = ti, [3]float64{1 - u - v, u, v}
	}
	c.fill(m, cands)
	// A volume point keeps its own position; only its other attributes come from the surface.
	for i, p := range cands {
		c.Positions[i] = f32x3(p.pos)
	}
	return nil
}

func sampleVertices(m *Mesh, o Options, rng *rand.Rand, c *Cloud) error {
	first := make([]int32, len(m.Positions))
	for i := range first {
		first[i] = -1
	}
	var verts []int32
	for ti, t := range m.Tris {
		for _, v := range t {
			if first[v] < 0 {
				first[v] = int32(ti)
				verts = append(verts, v)
			}
		}
	}
	slices.Sort(verts)
	if o.Points > len(verts) {
		return fmt.Errorf("pointcache: the mesh has %d vertices, fewer than the %d points asked for", len(verts), o.Points)
	}
	if o.Points > 0 && o.Points < len(verts) {
		// A partial Fisher-Yates shuffle picks the subset; sorting it back keeps the mesh's vertex order.
		for i := range o.Points {
			j := i + rng.IntN(len(verts)-i)
			verts[i], verts[j] = verts[j], verts[i]
		}
		verts = verts[:o.Points]
		slices.Sort(verts)
	}
	cands := make([]candidate, len(verts))
	for i, v := range verts {
		ti := first[v]
		var w [3]float64
		for k, tv := range m.Tris[ti] {
			if tv == v {
				w[k] = 1
				break
			}
		}
		cands[i] = candidate{pos: m.Positions[v], tri: ti, w: w}
	}
	c.fill(m, cands)
	for i, v := range verts {
		// A vertex keeps its own normal even where the triangle's weights would hand it a neighbour's.
		c.Normals[i] = f32x3(unit(m.Normals[v]))
	}
	return nil
}

// at is the position on triangle ti at barycentric weights w.
func (m *Mesh) at(ti int, w [3]float64) [3]float64 {
	t := m.Tris[ti]
	var p [3]float64
	for k, v := range t {
		for a := range 3 {
			p[a] += w[k] * m.Positions[v][a]
		}
	}
	return p
}

func (c *Cloud) fill(m *Mesh, cands []candidate) {
	n := len(cands)
	c.Positions = make([][3]float32, n)
	c.Normals = make([][3]float32, n)
	c.Colors = make([][4]float32, n)
	c.UVs = make([][2]float32, n)
	c.Albedo = make([][4]float32, n)
	c.Tris = make([]int32, n)
	for i, cd := range cands {
		pos, nrm, col, uv, alb := m.point(int(cd.tri), cd.w)
		c.Positions[i] = f32x3(pos)
		c.Normals[i] = f32x3(nrm)
		c.Colors[i] = f32x4(col)
		c.UVs[i] = [2]float32{float32(uv[0]), float32(uv[1])}
		c.Albedo[i] = f32x4(alb)
		c.Tris[i] = cd.tri
	}
}

func (c *Cloud) bound() {
	if len(c.Positions) == 0 {
		return
	}
	c.Min, c.Max = c.Positions[0], c.Positions[0]
	for _, p := range c.Positions {
		for a := range 3 {
			c.Min[a], c.Max[a] = min(c.Min[a], p[a]), max(c.Max[a], p[a])
		}
	}
}

func f32x3(v [3]float64) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }
func f32x4(v [4]float64) [4]float32 {
	return [4]float32{float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3])}
}
