package collision

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

const (
	// CutterMinCorners is how many polygon corners a piece needs for a Cutter to take the place of the exact hulls of its cuts.
	CutterMinCorners = 60000
	// cutterPairs is how many pairs of opposite directions a side's farthest points are taken in. The hull of those points of a round side is about a quarter of a percent smaller than its exact hull.
	cutterPairs = 1024
)

// Cutter finds the outermost points of what parallel planes leave of a surface on either side. A decomposition weighs dozens of cuts of a piece and keeps one by the volume of the hulls on both sides. The exact hull of a side of a dense surface has nearly as many corners as the side has vertices, so a dense piece's cuts are weighed by the hulls of the points farthest out in cutterPairs pairs of directions instead, which one pass over the surface finds for all parallel planes at once; the pieces that are kept get their exact hulls.
type Cutter struct {
	polys [][]cadcore.Vec3
	// verts are the distinct corners of polys in the order they first appear.
	verts []cadcore.Vec3
}

// NewCutter returns a Cutter for the surface polys.
func NewCutter(polys [][]cadcore.Vec3) *Cutter {
	c := &Cutter{polys: polys}
	seen := make(map[cadcore.Vec3]struct{}, len(polys))
	for _, poly := range polys {
		for _, p := range poly {
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				c.verts = append(c.verts, p)
			}
		}
	}
	return c
}

// CutSides are the outermost points of the surface below and above a plane, some of them more than once.
type CutSides struct{ Below, Above []cadcore.Vec3 }

// Cut returns the outermost points on both sides of each plane normal·p = ds[i], where ds increases by more than 2*eps from one to the next. A polygon within eps of a plane is on the side its normal points away from, the side the solid is on, and otherwise only counts on the sides it reaches into. The result does not depend on the number of CPU cores.
func (c *Cutter) Cut(normal cadcore.Vec3, ds []float64, eps float64) []CutSides {
	// Zone 2i lies between planes i-1 and i, zone 2i+1 within eps of plane i.
	zone := func(t float64) int {
		i, _ := slices.BinarySearch(ds, t-eps)
		if i < len(ds) && t >= ds[i]-eps {
			return 2*i + 1
		}
		return 2 * i
	}
	zones := 2*len(ds) + 1
	groups := make([][]cadcore.Vec3, zones, zones+2*len(ds))
	at := make([]int, len(c.verts))
	size := make([]int, zones)
	for i, p := range c.verts {
		at[i] = zone(p.Dot(normal))
		size[at[i]]++
	}
	for z, n := range size {
		groups[z] = make([]cadcore.Vec3, 0, n)
	}
	for i, p := range c.verts {
		groups[at[i]] = append(groups[at[i]], p)
	}

	// The points on a plane belong to the sides their polygons reach into, so each plane has two more groups: those of its below side and those of its above side.
	rim := make([][]cadcore.Vec3, 2*len(ds))
	for _, poly := range c.polys {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range poly {
			t := p.Dot(normal)
			lo, hi = min(lo, t), max(hi, t)
		}
		first, _ := slices.BinarySearch(ds, lo-eps)
		for i := first; i < len(ds) && ds[i] <= hi+eps; i++ {
			below, above := lo < ds[i]-eps, hi > ds[i]+eps
			if !below && !above {
				below = polyNormal(poly).Dot(normal) > 0
				above = !below
			}
			for k, p := range poly {
				t := p.Dot(normal) - ds[i]
				var q cadcore.Vec3
				switch u := poly[(k+1)%len(poly)]; {
				case math.Abs(t) <= eps:
					q = p
				default:
					s := u.Dot(normal) - ds[i]
					if math.Abs(s) <= eps || (t < 0) == (s < 0) {
						continue
					}
					q = p.Lerp(u, t/(t-s))
				}
				if below {
					rim[2*i] = append(rim[2*i], q)
				}
				if above {
					rim[2*i+1] = append(rim[2*i+1], q)
				}
			}
		}
	}
	groups = append(groups, rim...)

	// far[2k] and far[2k+1] hold each group's farthest point along direction k and against it.
	dirs := cutterDirections()
	far := make([][]farthest, 2*len(dirs))
	Parallel(len(dirs), func(k int) {
		along, against := make([]farthest, len(groups)), make([]farthest, len(groups))
		for g, pts := range groups {
			along[g], against[g] = farthestAlong(pts, dirs[k])
		}
		far[2*k], far[2*k+1] = along, against
	})

	sides := make([]CutSides, len(ds))
	Parallel(len(ds), func(i int) {
		pick := func(first, last, rim int) []cadcore.Vec3 {
			var pts []cadcore.Vec3
			for _, f := range far {
				best := rim
				for g := first; g < last; g++ {
					if f[g].d > f[best].d {
						best = g
					}
				}
				if f[best].i >= 0 {
					pts = append(pts, groups[best][f[best].i])
				}
			}
			return pts
		}
		sides[i] = CutSides{Below: pick(0, 2*i+1, zones+2*i), Above: pick(2*i+2, zones, zones+2*i+1)}
	})
	return sides
}

// cutterDirections are the directions of cutterPairs, with the axes among them so that a side's bounds are exact.
var cutterDirections = sync.OnceValue(func() []cadcore.Vec3 {
	return append(spreadDirections(cutterPairs-3), cadcore.Vec3{X: 1}, cadcore.Vec3{Y: 1}, cadcore.Vec3{Z: 1})
})

// spreadDirections returns n unit vectors spread evenly over a half sphere by the golden angle.
func spreadDirections(n int) []cadcore.Vec3 {
	golden := math.Pi * (3 - math.Sqrt(5))
	dirs := make([]cadcore.Vec3, n)
	for i := range dirs {
		z := (float64(i) + 0.5) / float64(n)
		r := math.Sqrt(1 - z*z)
		s, c := math.Sincos(golden * float64(i))
		dirs[i] = cadcore.Vec3{X: r * c, Y: r * s, Z: z}
	}
	return dirs
}

// farthest is the index of the point of a list farthest along a direction and its distance that way, or -1 and -Inf for an empty list.
type farthest struct {
	d float64
	i int
}

// farthestAlong returns the points of pts farthest along u and against it, the first of equals.
func farthestAlong(pts []cadcore.Vec3, u cadcore.Vec3) (along, against farthest) {
	hi, lo := farthest{math.Inf(-1), -1}, farthest{math.Inf(1), -1}
	for i, p := range pts {
		d := p.Dot(u)
		if d > hi.d {
			hi = farthest{d, i}
		}
		if d < lo.d {
			lo = farthest{d, i}
		}
	}
	return hi, farthest{-lo.d, lo.i}
}

// Parallel calls f for every i in [0, n) from as many goroutines as there are CPU cores. The order of the calls is not defined.
func Parallel(n int, f func(i int)) {
	workers := min(n, runtime.GOMAXPROCS(0))
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}
