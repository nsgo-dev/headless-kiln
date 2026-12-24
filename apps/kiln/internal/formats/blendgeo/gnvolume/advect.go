package gnvolume

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Grid Advect. Written from the Blender manual, the published advection schemes (semi-Lagrangian tracing, the Runge-Kutta methods, MacCormack and BFECC as Selle et al. 2008 give them) and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_advect_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The Integration Scheme and Limiter menus of Grid Advect.
const (
	advectSemiLagrangian = 0
	advectMidpoint       = 1
	advectRK3            = 2
	advectRK4            = 3
	advectMacCormack     = 4
	advectBFECC          = 5

	limitNone   = 0
	limitClamp  = 1
	limitRevert = 2
)

// uniformTolerance is how far apart, relative to their size, a grid's voxel sizes along its axes may be for Grid Advect to take them as one: Blender 5.2 advects a grid scaled by 1 + 1e-7 along one axis and refuses one scaled by 1 + 1e-5.
const uniformTolerance = 1e-6

// gridAdvect moves a float or vector grid's values along the velocity grid for Time Step. Each voxel traces back through the velocity, read by trilinear interpolation of the values the velocity grid holds, active or not, by the Integration Scheme, and takes the grid's trilinear value there; MacCormack and BFECC trace back by one semi-Lagrangian step and add the error of a trace forward. The grid's tiles become voxels and its voxels grow across faces by as many voxels as the fastest velocity, active, in a tile or the background, moves in Time Step, rounded up; each voxel that comes out the background is left inactive. With MacCormack or BFECC, Clamp keeps each value within the eight the trace back reads, vectors compared by X, then Y, then Z, and Revert takes the semi-Lagrangian value for one outside them. A grid whose voxels are not cubes along its axes, which Blender reports, or no velocity grid leaves the grid as it is; grids of other types make none.
func gridAdvect(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	vel, err := x.In("Velocity")
	if err != nil {
		return err
	}
	dt, err := x.Single("Time Step", gn.TFloat)
	if err != nil {
		return err
	}
	scheme, err := x.Single("Integration Scheme", gn.TMenu)
	if err != nil {
		return err
	}
	limiter, err := x.Single("Limiter", gn.TMenu)
	if err != nil {
		return err
	}
	if t != gn.TFloat && t != gn.TVector {
		setGrid(x, "Grid", t, nil)
		return nil
	}
	size, cubic := voxelSize(g)
	if g == nil || vel.Grid == nil || !cubic {
		setGrid(x, "Grid", t, g)
		return nil
	}
	if vel.Type != gn.TVector {
		return fmt.Errorf("its velocity is a %s grid, not a vector grid", vel.Type)
	}
	toVel, ok := vel.Grid.ObjectToIndex()
	if !ok {
		setGrid(x, "Grid", t, g)
		return nil
	}
	a := &advection{g: g, vel: vel.Grid, toVel: toVel, size: size, vector: t == gn.TVector}
	out, err := a.run(float64(dt.F[0]), scheme.I[0], limiter.I[0])
	if err != nil {
		return err
	}
	setGrid(x, "Grid", t, out)
	return nil
}

// voxelSize returns the signed voxel size along each of g's axes, and whether its transform only scales them alike, up to sign, and moves them.
func voxelSize(g *gn.Grid) ([3]float64, bool) {
	if g == nil {
		return [3]float64{}, false
	}
	m := g.Transform
	size := [3]float64{m[0], m[5], m[10]}
	s := math.Abs(size[0])
	if s == 0 || m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return size, false
	}
	tol := uniformTolerance * s
	for _, o := range []float64{m[1], m[2], m[4], m[6], m[8], m[9]} {
		if math.Abs(o) > tol {
			return size, false
		}
	}
	return size, math.Abs(math.Abs(size[1])-s) <= tol && math.Abs(math.Abs(size[2])-s) <= tol
}

// advection holds what one Grid Advect evaluation reads: the grid, the velocity grid, the map into the velocity grid's index space and the grid's voxel size.
type advection struct {
	g, vel *gn.Grid
	toVel  func(p [3]float64) [3]float64
	size   [3]float64
	vector bool
}

// velocity is the velocity at index-space point p of the grid, in voxels of the grid per unit of time.
func (a *advection) velocity(p [3]float64) [3]float64 {
	v := trilinear(a.vel, a.toVel(a.g.IndexToObject(p)))
	return [3]float64{v[0] / a.size[0], v[1] / a.size[1], v[2] / a.size[2]}
}

// trace returns where the point at voxel c was Time Step h earlier, by the scheme's Runge-Kutta method; MacCormack and BFECC trace by one step.
func (a *advection) trace(c [3]int32, h float64, scheme int32) [3]float64 {
	p := [3]float64{float64(c[0]), float64(c[1]), float64(c[2])}
	// back is p moved back by h times the sum of the velocities vs, each times its weight in ws.
	back := func(ws []float64, vs ...[3]float64) [3]float64 {
		q := p
		for i, v := range vs {
			for ax := range 3 {
				q[ax] -= h * ws[i] * v[ax]
			}
		}
		return q
	}
	k1 := a.velocity(p)
	switch scheme {
	case advectMidpoint:
		return back([]float64{1}, a.velocity(back([]float64{0.5}, k1)))
	case advectRK3:
		k2 := a.velocity(back([]float64{0.5}, k1))
		k3 := a.velocity(back([]float64{-1, 2}, k1, k2))
		return back([]float64{1.0 / 6, 4.0 / 6, 1.0 / 6}, k1, k2, k3)
	case advectRK4:
		k2 := a.velocity(back([]float64{0.5}, k1))
		k3 := a.velocity(back([]float64{0.5}, k2))
		k4 := a.velocity(back([]float64{1}, k3))
		return back([]float64{1.0 / 6, 2.0 / 6, 2.0 / 6, 1.0 / 6}, k1, k2, k3, k4)
	}
	return back([]float64{1}, k1)
}

// reach is how many voxels the fastest velocity the velocity grid holds, active, in a tile or as its background, moves in Time Step h, rounded up.
func (a *advection) reach(h float64) float64 {
	speed := func(v gn.GridValue) float64 {
		return math.Sqrt(v[0]*v[0]/(a.size[0]*a.size[0]) + v[1]*v[1]/(a.size[1]*a.size[1]) + v[2]*v[2]/(a.size[2]*a.size[2]))
	}
	top := speed(a.vel.Background)
	for _, it := range a.vel.Active() {
		top = max(top, speed(it.Value))
	}
	return math.Ceil(top * math.Abs(h))
}

// run advects the grid for Time Step h.
func (a *advection) run(h float64, scheme, limiter int32) (*gn.Grid, error) {
	reach := a.reach(h)
	if math.IsNaN(reach) || reach > maxVoxels {
		return nil, fmt.Errorf("its velocity moves more than %d voxels", maxVoxels)
	}
	voxels, err := a.g.Voxelize(maxVoxels)
	if err != nil {
		return nil, err
	}
	topo := map[[3]int32]bool{}
	for _, it := range voxels.Active() {
		topo[it.Coord] = true
	}
	nb := neighbours(connectFace)
	for range int(reach) {
		grown := make(map[[3]int32]bool, len(topo))
		for c := range topo {
			grown[c] = true
			for _, d := range nb {
				grown[offset(c, d)] = true
			}
		}
		if len(grown) > maxVoxels {
			return nil, fmt.Errorf("its advected voxels are more than %d", maxVoxels)
		}
		topo = grown
	}
	bg := a.g.Background
	// over samples src along the trace of each voxel for h, making a grid of them over the grown voxels.
	over := func(src *gn.Grid, h float64, scheme int32) *gn.Grid {
		out := gn.NewGrid(a.g.Type, bg)
		out.Transform = a.g.Transform
		for c := range topo {
			out.Set(c, trilinear(src, a.trace(c, h, scheme)), true)
		}
		return out
	}
	// corrected is v plus half of p minus q, the error a trace forward and back finds.
	corrected := func(v, p, q gn.GridValue) gn.GridValue {
		for k := range v {
			v[k] += (p[k] - q[k]) / 2
		}
		return v
	}
	var hat, res *gn.Grid
	switch scheme {
	case advectMacCormack:
		hat = over(a.g, h, scheme)
		back := over(hat, -h, scheme)
		res = gn.NewGrid(a.g.Type, bg)
		res.Transform = a.g.Transform
		for c := range topo {
			v, _ := hat.Get(c)
			p, _ := a.g.Get(c)
			q, _ := back.Get(c)
			res.Set(c, corrected(v, p, q), true)
		}
	case advectBFECC:
		hat = over(a.g, h, scheme)
		back := over(hat, -h, scheme)
		bar := gn.NewGrid(a.g.Type, bg)
		bar.Transform = a.g.Transform
		for c := range topo {
			p, _ := a.g.Get(c)
			q, _ := back.Get(c)
			bar.Set(c, corrected(p, p, q), true)
		}
		res = over(bar, h, scheme)
	default:
		res = over(a.g, h, scheme)
	}
	out := gn.NewGrid(a.g.Type, bg)
	out.Transform = a.g.Transform
	out.LevelSet = a.g.LevelSet
	for c := range topo {
		v, _ := res.Get(c)
		if limiter != limitNone && hat != nil {
			if lo, hi := a.bounds(c, h); a.less(v, lo) || a.less(hi, v) {
				switch {
				case limiter == limitRevert:
					v, _ = hat.Get(c)
				case a.less(v, lo):
					v = lo
				default:
					v = hi
				}
			}
		}
		if !sameFloat32(v, bg) {
			out.Set(c, v, true)
		}
	}
	return out, nil
}

// bounds returns the least and greatest of the eight values of the grid a semi-Lagrangian trace back from voxel c reads.
func (a *advection) bounds(c [3]int32, h float64) (lo, hi gn.GridValue) {
	p := a.trace(c, h, advectSemiLagrangian)
	base := [3]int32{int32(math.Floor(p[0])), int32(math.Floor(p[1])), int32(math.Floor(p[2]))}
	for n := range 8 {
		v, _ := a.g.Get([3]int32{base[0] + int32(n>>2&1), base[1] + int32(n>>1&1), base[2] + int32(n&1)})
		if n == 0 || a.less(v, lo) {
			lo = v
		}
		if n == 0 || a.less(hi, v) {
			hi = v
		}
	}
	return lo, hi
}

// less orders grid values: floats by value, vectors by X, then Y, then Z.
func (a *advection) less(u, v gn.GridValue) bool {
	if !a.vector {
		return u[0] < v[0]
	}
	for k := range 3 {
		if u[k] != v[k] {
			return u[k] < v[k]
		}
	}
	return false
}

// sameFloat32 reports whether u and v are the same in single precision, as Blender's grids hold them.
func sameFloat32(u, v gn.GridValue) bool {
	for k := range u {
		if float32(u[k]) != float32(v[k]) {
			return false
		}
	}
	return true
}
