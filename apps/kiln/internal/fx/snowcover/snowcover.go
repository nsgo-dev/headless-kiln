// Package snowcover builds the cover shells of kiln snow: closed layers of snow, moss, sand or ash lying on the surfaces of a model that face a cover direction and see the sky, as Blender's Real Snow add-on and Houdini's snow buildup make them.
//
// The cover is a height field along the cover direction, sampled on a regular grid across it, so the shell's tessellation follows the grid spacing rather than the source's. Each grid column takes the first surface a ray falling along the direction meets; that surface receives when it faces the direction within the angle limit and enough of a cone of rays around the direction escapes from it. A column whose first surface does not receive gets nothing, so what lies under a table top or a roof stays bare. Neighbouring columns join into one sheet only when their surfaces belong to the same owner and do not step further apart than the angle limit allows, which keeps a table top's sheet apart from the floor's.
package snowcover

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

// Defaults of Options.
const (
	DefaultAngle      = 45.0
	DefaultThickness  = 0.05
	DefaultLip        = 0.02
	DefaultNoise      = 0.35
	DefaultNoiseScale = 0.5
	DefaultRays       = 8
	DefaultSky        = 0.5
	DefaultSeed       = 1
	// MaxRays bounds Options.Rays.
	MaxRays = 64
	// MaxSamples bounds the grid; a finer Options.Edge is coarsened until the grid fits, and Result.Edge says what was used.
	MaxSamples = 1 << 22
)

const (
	// skyConeDeg is the half angle of the cone of sky rays around the cover direction.
	skyConeDeg = 60.0
	// sinkRatio is how far below the source surface, as a share of the thickness, the shell's bottom lies, so no gap shows between them.
	sinkRatio = 0.1
	// maxTriSamples bounds the points each facing source triangle is sampled at for the area statistics.
	maxTriSamples = 64
	smoothPasses  = 2
)

// Options shape a cover.
type Options struct {
	// Dir is the cover direction, the way the surface that receives faces (up for snow); it need not be unit length.
	Dir [3]float64
	// Angle is the largest angle in degrees between a receiving surface's normal and Dir, below 90.
	Angle float64
	// Thickness is the cover's depth in metres where it is fully exposed, before noise.
	Thickness float64
	// Coverage is the share of the receiving surface covered, from 0 to 1; below 1 a low-frequency noise picks the bare patches.
	Coverage float64
	// Noise is how much the depth varies, from 0 (even) to 1 (between nothing and twice Thickness), over features NoiseScale metres across.
	Noise, NoiseScale float64
	// Lip is how far in metres the cover reaches past the edge of the surface it lies on, hanging over it.
	Lip float64
	// Edge is the grid spacing in metres, which is about the shell's edge length; 0 picks one from Thickness, Lip and the size of the receiving surface.
	Edge float64
	// Rays is how many sky rays each sample casts, from 1 to MaxRays, in jittered directions within a cone around Dir fixed by Seed.
	Rays int
	// Sky is the share of sky rays that must escape for a sample to receive, from 0 to 1; the depth also scales with that share.
	Sky float64
	// Seed fixes the sky rays and the noise.
	Seed int64
}

// DefaultOptions returns snow falling straight down.
func DefaultOptions() Options {
	return Options{
		Dir:        [3]float64{0, 1, 0},
		Angle:      DefaultAngle,
		Thickness:  DefaultThickness,
		Coverage:   1,
		Noise:      DefaultNoise,
		NoiseScale: DefaultNoiseScale,
		Lip:        DefaultLip,
		Rays:       DefaultRays,
		Sky:        DefaultSky,
		Seed:       DefaultSeed,
	}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	for _, c := range o.Dir {
		if !finite(c) {
			return fmt.Errorf("direction must be finite, got %v", o.Dir)
		}
	}
	switch {
	case length(o.Dir) < 1e-9:
		return errors.New("direction must not be zero")
	case !finite(o.Angle) || o.Angle <= 0 || o.Angle >= 90:
		return fmt.Errorf("angle must be in (0, 90) degrees, got %v", o.Angle)
	case !finite(o.Thickness) || o.Thickness <= 0:
		return fmt.Errorf("thickness must be > 0, got %v", o.Thickness)
	case !finite(o.Coverage) || o.Coverage < 0 || o.Coverage > 1:
		return fmt.Errorf("coverage must be in [0, 1], got %v", o.Coverage)
	case !finite(o.Noise) || o.Noise < 0 || o.Noise > 1:
		return fmt.Errorf("noise must be in [0, 1], got %v", o.Noise)
	case !finite(o.NoiseScale) || o.NoiseScale <= 0:
		return fmt.Errorf("noise scale must be > 0, got %v", o.NoiseScale)
	case !finite(o.Lip) || o.Lip < 0:
		return fmt.Errorf("lip must be >= 0, got %v", o.Lip)
	case !finite(o.Edge) || o.Edge < 0:
		return fmt.Errorf("edge must be >= 0, got %v", o.Edge)
	case o.Rays < 1 || o.Rays > MaxRays:
		return fmt.Errorf("rays must be in [1, %d], got %d", MaxRays, o.Rays)
	case !finite(o.Sky) || o.Sky < 0 || o.Sky > 1:
		return fmt.Errorf("sky must be in [0, 1], got %v", o.Sky)
	}
	return nil
}

// Tri is a world-space source triangle, counter-clockwise seen from its front, and the owner its cover belongs to.
type Tri struct {
	P     [3][3]float64
	Owner int32
	// Occluder keeps the cover off the triangle while it still hides the sky.
	Occluder bool
}

// Stats measure one owner's cover, or all of them.
type Stats struct {
	// FacingArea is the area in square metres of the source surface facing the cover direction within the angle limit.
	FacingArea float64 `json:"facingArea"`
	// ReceivingArea is the part of FacingArea the cover lies on: seen from the sky and kept by the coverage.
	ReceivingArea float64 `json:"receivingArea"`
	// OccludedFraction is the share of FacingArea hidden from the sky.
	OccludedFraction float64 `json:"occludedFraction"`
	Vertices         int     `json:"vertices"`
	Triangles        int     `json:"triangles"`
	// MaxThickness is the cover's greatest depth above the source surface, in metres.
	MaxThickness float64 `json:"maxThickness"`
	occluded     float64
}

// Shell is the closed cover of one owner in world space. Its first Top vertices are the upper surface and the next Top the bottom, in the same order; the first TopTriangles triangles are the upper surface.
type Shell struct {
	Owner     int32
	Positions [][3]float64
	Normals   [][3]float64
	// UVs are the positions across the cover direction, in metres, with V down in the image so that the upper surface reads unmirrored; the bottom, hidden in the source, shares them.
	UVs          [][2]float64
	Indices      []uint32
	Top          int
	TopTriangles int
}

// Result is a cover: the shells of the owners it lies on, in owner order, the statistics of every owner and their total, and the grid spacing used.
type Result struct {
	Shells []Shell
	Owners []Stats
	Total  Stats
	Edge   float64
}

type sample struct {
	h, sky, thick float64
	tri           int32
	recv          bool
	exposed       bool
}

type cover struct {
	o           Options
	d, e1, e2   [3]float64
	tris        []Tri
	normals     [][3]float64
	facing      []bool
	bvh         *scenecore7.SurfaceBVH
	eps, far    float64
	cone        []coneDir
	maskThr     float64
	edge        float64
	u0, v0      float64
	nu, nv      int
	smp         []sample
	maxStep     float64
	coverActive bool
	// bvhTop is the height along the cover direction the column rays start from, above every triangle.
	bvhTop float64
}

type coneDir struct{ c, s, phi float64 }

// Build covers tris, whose owners run from 0 to owners-1. The result depends only on tris and o, never on the machine's core count.
func Build(ctx context.Context, tris []Tri, owners int, o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	for _, t := range tris {
		if t.Owner < 0 || int(t.Owner) >= owners {
			return nil, fmt.Errorf("triangle owner %d out of range [0, %d)", t.Owner, owners)
		}
	}
	c := &cover{o: o, tris: tris}
	c.d = scale(o.Dir, 1/length(o.Dir))
	c.e1, c.e2 = basis(c.d)
	res := &Result{Owners: make([]Stats, owners)}
	cosMax := math.Cos(o.Angle * math.Pi / 180)
	pos := make([][3][3]float64, len(tris))
	c.normals = make([][3]float64, len(tris))
	c.facing = make([]bool, len(tris))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	wMin, wMax := math.Inf(1), math.Inf(-1)
	fuMin, fvMin, fuMax, fvMax := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, t := range tris {
		pos[i] = t.P
		n := cross(sub(t.P[1], t.P[0]), sub(t.P[2], t.P[0]))
		l := length(n)
		for _, p := range t.P {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
			w := dot(p, c.d)
			wMin, wMax = math.Min(wMin, w), math.Max(wMax, w)
		}
		if l == 0 {
			continue
		}
		n = scale(n, 1/l)
		c.normals[i] = n
		if t.Occluder || dot(n, c.d) < cosMax {
			continue
		}
		c.facing[i] = true
		res.Owners[t.Owner].FacingArea += l / 2
		for _, p := range t.P {
			u, v := dot(p, c.e1), dot(p, c.e2)
			fuMin, fuMax = math.Min(fuMin, u), math.Max(fuMax, u)
			fvMin, fvMax = math.Min(fvMin, v), math.Max(fvMax, v)
		}
	}
	if math.IsInf(fuMin, 1) {
		res.Total = total(res.Owners)
		return res, nil
	}
	diag := length(sub(hi, lo))
	c.eps = 1e-5 * math.Max(diag, 1e-3)
	c.far = 4*diag + 1
	c.bvh = scenecore8.NewSurfaceBVH(pos)
	c.makeCone()

	ext := math.Max(fuMax-fuMin, fvMax-fvMin)
	edge := o.Edge
	if edge == 0 {
		edge = math.Min(math.Max((o.Thickness+o.Lip)/2, ext/512), math.Max(ext/16, 1e-4))
	}
	for {
		pad := o.Lip + 2*edge
		c.u0 = (math.Floor((fuMin-pad)/edge) + 0.5) * edge
		c.v0 = (math.Floor((fvMin-pad)/edge) + 0.5) * edge
		c.nu = int(math.Ceil((fuMax+pad-c.u0)/edge)) + 1
		c.nv = int(math.Ceil((fvMax+pad-c.v0)/edge)) + 1
		if c.nu*c.nv <= MaxSamples {
			break
		}
		edge *= 1.25
	}
	c.edge, res.Edge = edge, edge
	c.maxStep = edge*math.Tan(math.Min(o.Angle, 80)*math.Pi/180)*1.5 + c.eps

	if err := c.sampleGrid(ctx, wMin, wMax); err != nil {
		return nil, err
	}
	c.pickCoverage()
	if err := c.measure(ctx, res.Owners); err != nil {
		return nil, err
	}
	labels := c.islands()
	for owner := range owners {
		sh := c.shell(int32(owner), labels, &res.Owners[owner])
		if sh != nil {
			res.Shells = append(res.Shells, *sh)
		}
	}
	res.Total = total(res.Owners)
	return res, nil
}

// makeCone draws the sky ray directions, stratified in elevation and jittered from Seed, as angles around the cover direction.
func (c *cover) makeCone() {
	rng := rand.New(rand.NewPCG(uint64(c.o.Seed), 0x5eed_c0e7))
	cosCone := math.Cos(skyConeDeg * math.Pi / 180)
	n := c.o.Rays
	c.cone = make([]coneDir, n)
	for k := range c.cone {
		ct := 1 - (1-cosCone)*(float64(k)+rng.Float64())/float64(n)
		c.cone[k] = coneDir{c: ct, s: math.Sqrt(math.Max(0, 1-ct*ct)), phi: 2 * math.Pi * (float64(k)*0.6180339887498949 + rng.Float64()/float64(n))}
	}
}

// skyShare returns the share of sky rays from p, on triangle tri, that escape; the cone turns by rot so neighbouring samples do not band.
func (c *cover) skyShare(p [3]float64, tri int32, rot float64) float64 {
	n := c.normals[tri]
	org := add(p, scale(n, c.eps))
	esc, cast := 0, 0
	for _, k := range c.cone {
		phi := k.phi + rot
		dir := add(scale(c.d, k.c), add(scale(c.e1, k.s*math.Cos(phi)), scale(c.e2, k.s*math.Sin(phi))))
		if dot(dir, n) <= 0.02 {
			continue
		}
		cast++
		if !c.bvh.AnyHit(org, dir, c.eps, c.far, tri) {
			esc++
		}
	}
	if cast == 0 {
		return 0
	}
	return float64(esc) / float64(cast)
}

func (c *cover) world(u, v, w float64) [3]float64 {
	return add(add(scale(c.e1, u), scale(c.e2, v)), scale(c.d, w))
}

// sampleGrid finds each column's first surface and whether it is exposed.
func (c *cover) sampleGrid(ctx context.Context, wMin, wMax float64) error {
	c.smp = make([]sample, c.nu*c.nv)
	wTop := wMax + c.edge + c.eps
	c.bvhTop = wTop
	tmax := wTop - wMin + c.edge
	down := scale(c.d, -1)
	return parallel(ctx, c.nv, func(j int) {
		for i := range c.nu {
			s := &c.smp[j*c.nu+i]
			s.tri = -1
			u, v := c.u0+float64(i)*c.edge, c.v0+float64(j)*c.edge
			ti, t, ok := c.bvh.ClosestHit(c.world(u, v, wTop), down, 0, tmax, -1)
			if !ok {
				continue
			}
			s.tri, s.h = ti, wTop-t
			if !c.facing[ti] {
				continue
			}
			s.sky = c.skyShare(c.world(u, v, s.h), ti, rotation(uint64(j*c.nu+i), c.o.Seed))
			s.exposed = s.sky >= c.o.Sky && s.sky > 0
		}
	})
}

func (c *cover) mask(p [3]float64) float64 {
	sc := 2 * c.o.NoiseScale
	return sceneterraingen.FBM3(p[0]/sc, p[1]/sc, p[2]/sc, 3, 2, 0.5, uint64(c.o.Seed)+0x9e3779b9)
}

func (c *cover) depthNoise(p [3]float64) float64 {
	sc := c.o.NoiseScale
	f := sceneterraingen.FBM3(p[0]/sc, p[1]/sc, p[2]/sc, 4, 2, 0.5, uint64(c.o.Seed))
	return math.Max(0, 1+c.o.Noise*clamp(4*(f-0.5), -1, 1))
}

// pickCoverage sets the mask threshold that keeps Coverage of the exposed samples, then which samples receive and how deep.
func (c *cover) pickCoverage() {
	c.maskThr = math.Inf(-1)
	if c.o.Coverage < 1 {
		c.coverActive = true
		var vals []float64
		for k := range c.smp {
			if c.smp[k].exposed {
				vals = append(vals, c.mask(c.samplePoint(k)))
			}
		}
		slices.Sort(vals)
		if i := int(math.Floor((1 - c.o.Coverage) * float64(len(vals)))); i >= len(vals) {
			c.maskThr = math.Inf(1)
		} else {
			c.maskThr = vals[i]
		}
	}
	for k := range c.smp {
		s := &c.smp[k]
		if !s.exposed {
			continue
		}
		p := c.samplePoint(k)
		if c.coverActive && c.mask(p) < c.maskThr {
			continue
		}
		s.recv = true
		s.thick = c.o.Thickness * s.sky * c.depthNoise(p)
	}
}

func (c *cover) samplePoint(k int) [3]float64 {
	i, j := k%c.nu, k/c.nu
	return c.world(c.u0+float64(i)*c.edge, c.v0+float64(j)*c.edge, c.smp[k].h)
}

// measure fills each owner's area statistics by sampling its facing triangles themselves, so surfaces no grid column reaches, such as one under a roof, count as occluded.
func (c *cover) measure(ctx context.Context, owners []Stats) error {
	type acc struct{ occ, recv float64 }
	per := make([]acc, len(c.tris))
	err := parallel(ctx, len(c.tris), func(ti int) {
		if !c.facing[ti] {
			return
		}
		t := c.tris[ti].P
		e1, e2 := sub(t[1], t[0]), sub(t[2], t[0])
		area := length(cross(e1, e2)) / 2
		k := int(math.Ceil(area / (c.edge * c.edge)))
		k = max(1, min(k, maxTriSamples))
		n := c.normals[ti]
		w := area / float64(k)
		for s := range k {
			r1 := math.Mod((float64(s)+0.5)*0.7548776662466927, 1)
			r2 := math.Mod((float64(s)+0.5)*0.5698402909980532, 1)
			if r1+r2 > 1 {
				r1, r2 = 1-r1, 1-r2
			}
			p := add(t[0], add(scale(e1, r1), scale(e2, r2)))
			open := !c.bvh.AnyHit(add(p, scale(n, c.eps)), c.d, c.eps, c.far, int32(ti))
			if open {
				sky := c.skyShare(p, int32(ti), rotation(uint64(ti)<<8|uint64(s), c.o.Seed+1))
				open = sky >= c.o.Sky && sky > 0
			}
			switch {
			case !open:
				per[ti].occ += w
			case !c.coverActive || c.mask(p) >= c.maskThr:
				per[ti].recv += w
			}
		}
	})
	if err != nil {
		return err
	}
	for ti, a := range per {
		st := &owners[c.tris[ti].Owner]
		st.occluded += a.occ
		st.ReceivingArea += a.recv
	}
	for i := range owners {
		if owners[i].FacingArea > 0 {
			owners[i].OccludedFraction = math.Min(1, owners[i].occluded/owners[i].FacingArea)
		}
	}
	return nil
}

// islands joins receiving samples into sheets and returns each sample's sheet, the index of its root sample, or -1.
func (c *cover) islands() []int32 {
	parent := make([]int32, len(c.smp))
	for k := range parent {
		parent[k] = int32(k)
	}
	var find func(k int32) int32
	find = func(k int32) int32 {
		for parent[k] != k {
			parent[k] = parent[parent[k]]
			k = parent[k]
		}
		return k
	}
	join := func(a, b int) {
		sa, sb := &c.smp[a], &c.smp[b]
		if !sb.recv || c.tris[sa.tri].Owner != c.tris[sb.tri].Owner || math.Abs(sa.h-sb.h) > c.maxStep {
			return
		}
		ra, rb := find(int32(a)), find(int32(b))
		if ra != rb {
			parent[max(ra, rb)] = min(ra, rb)
		}
	}
	for j := range c.nv {
		for i := range c.nu {
			k := j*c.nu + i
			if !c.smp[k].recv {
				continue
			}
			if i+1 < c.nu {
				join(k, k+1)
			}
			if j+1 < c.nv {
				join(k, k+c.nu)
			}
		}
	}
	labels := make([]int32, len(c.smp))
	for k := range labels {
		labels[k] = -1
		if c.smp[k].recv {
			labels[k] = find(int32(k))
		}
	}
	return labels
}

func total(owners []Stats) Stats {
	var t Stats
	for _, s := range owners {
		t.FacingArea += s.FacingArea
		t.ReceivingArea += s.ReceivingArea
		t.occluded += s.occluded
		t.Vertices += s.Vertices
		t.Triangles += s.Triangles
		t.MaxThickness = math.Max(t.MaxThickness, s.MaxThickness)
	}
	if t.FacingArea > 0 {
		t.OccludedFraction = math.Min(1, t.occluded/t.FacingArea)
	}
	return t
}

// parallel runs f for 0..n-1 on every core and returns ctx's error if it was cancelled meanwhile.
func parallel(ctx context.Context, n int, f func(i int)) error {
	workers := max(1, min(runtime.GOMAXPROCS(0), n))
	var wg sync.WaitGroup
	next := make(chan int, workers)
	for range workers {
		wg.Go(func() {
			for i := range next {
				if ctx.Err() == nil {
					f(i)
				}
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
	return ctx.Err()
}

// rotation hashes key and seed to an angle in [0, 2π).
func rotation(key uint64, seed int64) float64 {
	x := key ^ uint64(seed)*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53) * 2 * math.Pi
}

// basis returns two unit vectors across d with e1 × e2 = d.
func basis(d [3]float64) (e1, e2 [3]float64) {
	a := [3]float64{1, 0, 0}
	if math.Abs(d[0]) > 0.9 {
		a = [3]float64{0, 1, 0}
	}
	e1 = cross(a, d)
	e1 = scale(e1, 1/length(e1))
	e2 = cross(d, e1)
	return e1, e2
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64     { return math.Sqrt(dot(a, a)) }
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
