package gnvolume

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The SDF grid filters: SDF Grid Offset, Mean, Median, Laplacian, Mean Curvature and Fillet, which change an SDF grid and then rebuild its narrow band. Written from the Blender manual, the level set literature (Osher and Fedkiw's upwind WENO derivatives and Godunov's scheme for reinitialisation) and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_sdffilter_fixtures.py and for probes of single profiles, without reference to Blender's or OpenVDB's source code.
//
// Each pass changes the active voxels, reading their neighbours whether active or not, and then tracks the surface: it activates the face neighbours of the active voxels, reinitialises the distances with three steps of a third of a voxel towards a gradient of length one, and deactivates every voxel at least the background from the surface, setting it to the background, negated inside.

var (
	// errNotLevelSet is the error for a grid that is not an SDF, which Blender's SDF Grid nodes stop on.
	errNotLevelSet = errors.New("its grid is not an SDF grid, such as Mesh to SDF Grid and Points to SDF Grid make, and the SDF Grid nodes read no other")
	// errUnevenVoxels is the error for an SDF grid whose voxels are not cubes.
	errUnevenVoxels = errors.New("its SDF grid's voxels are not cubes, which the SDF Grid nodes need")
)

// The reinitialisation of the narrow band: three forward Euler steps, each of 0.3 voxels.
const (
	normSteps = 3
	normCFL   = 0.3
)

// faces are the offsets of a voxel's face neighbours.
var faces = [6][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// levelSet is an SDF grid being filtered: the grid it was given, the grid as filtered, its voxel size and background, and its active voxels.
type levelSet struct {
	src, g *gn.Grid
	dx, bg float64
	on     [][3]int32
}

// sdfInput reads the node's Grid input as a level set to filter, nil for no grid.
func sdfInput(x *gn.Exec) (*levelSet, error) {
	g, err := grid(x, "Grid")
	if err != nil || g == nil {
		return nil, err
	}
	if !g.LevelSet {
		return nil, errNotLevelSet
	}
	var l [3]float64
	for a := range 3 {
		l[a] = math.Sqrt(g.Transform[4*a]*g.Transform[4*a] + g.Transform[4*a+1]*g.Transform[4*a+1] + g.Transform[4*a+2]*g.Transform[4*a+2])
	}
	if lo, hi := min(l[0], l[1], l[2]), max(l[0], l[1], l[2]); hi-lo > 1e-6*hi {
		return nil, errUnevenVoxels
	}
	v, err := g.Voxelize(maxVoxels)
	if err != nil {
		return nil, err
	}
	ls := &levelSet{src: g, g: v, dx: l[0], bg: g.Background[0]}
	ls.collect()
	return ls, nil
}

// collect lists the grid's active voxels.
func (l *levelSet) collect() {
	l.on = l.on[:0]
	for _, a := range l.g.Active() {
		l.on = append(l.on, a.Coord)
	}
}

func (l *levelSet) get(c [3]int32) float64 {
	v, _ := l.g.Get(c)
	return v[0]
}

// update sets each active voxel to f of it, all read before any is set, each rounded to a float.
func (l *levelSet) update(f func(c [3]int32) float64) {
	vs := make([]float64, len(l.on))
	for i, c := range l.on {
		vs[i] = float64(float32(f(c)))
	}
	for i, c := range l.on {
		l.g.Set(c, gn.GridValue{vs[i]}, true)
	}
}

// track rebuilds the narrow band after a pass.
func (l *levelSet) track() error {
	var grow [][3]int32
	for _, c := range l.on {
		for _, d := range faces {
			n := offset(c, d)
			if _, on := l.g.Get(n); !on {
				v, _ := l.g.Get(n)
				l.g.Set(n, v, true)
				grow = append(grow, n)
			}
		}
	}
	l.on = append(l.on, grow...)
	if len(l.on) > maxVoxels {
		return fmt.Errorf("its narrow band grows to more than %d voxels", maxVoxels)
	}
	for range normSteps {
		l.update(l.normStep)
	}
	for _, c := range l.on {
		if v := l.get(c); math.Abs(v) >= l.bg {
			l.g.Set(c, gn.GridValue{math.Copysign(l.bg, v)}, false)
		}
	}
	l.collect()
	return nil
}

// normStep is voxel c after one step of reinitialisation: φ - Δt S(φ) (|∇φ| - 1), with the gradient's length by Godunov's scheme from fifth-order WENO differences on either side, S(φ) = φ / sqrt(φ² + |∇φ|² Δx²) and Δt = 0.3 Δx.
func (l *levelSet) normStep(c [3]int32) float64 {
	f := l.get(c)
	g2 := 0.0
	for a := range 3 {
		var p [7]float64
		for m := range p {
			p[m] = l.get(step(c, a, int32(m-3)))
		}
		var d [6]float64
		for m := range d {
			d[m] = p[m+1] - p[m]
		}
		minus := weno5(d[0], d[1], d[2], d[3], d[4]) / l.dx
		plus := weno5(d[5], d[4], d[3], d[2], d[1]) / l.dx
		if f > 0 {
			g2 += max(sq(max(minus, 0)), sq(min(plus, 0)))
		} else {
			g2 += max(sq(min(minus, 0)), sq(max(plus, 0)))
		}
	}
	s := f / math.Sqrt(f*f+g2*l.dx*l.dx)
	if math.IsNaN(s) {
		return f
	}
	return f - normCFL*l.dx*s*(math.Sqrt(g2)-1)
}

func sq(v float64) float64 { return v * v }

// wenoEps keeps the weights of weno5 finite where the differences are equal. The value that came closest to Blender on grids with voxels of 0.1, 0.2, 0.23 and 0.33 is the same for differences not divided by the voxel size.
const wenoEps = 1e-8

// weno5 is the fifth-order WENO approximation, times the voxel size, of a derivative from five one-sided differences of neighbouring voxels, v1 the farthest upwind.
func weno5(v1, v2, v3, v4, v5 float64) float64 {
	s1 := 13.0/12*sq(v1-2*v2+v3) + 0.25*sq(v1-4*v2+3*v3)
	s2 := 13.0/12*sq(v2-2*v3+v4) + 0.25*sq(v2-v4)
	s3 := 13.0/12*sq(v3-2*v4+v5) + 0.25*sq(3*v3-4*v4+v5)
	a1, a2, a3 := 0.1/sq(s1+wenoEps), 0.6/sq(s2+wenoEps), 0.3/sq(s3+wenoEps)
	return (a1*(v1/3-7*v2/6+11*v3/6) + a2*(-v2/6+5*v3/6+v4/3) + a3*(v3/3+5*v4/6-v5/6)) / (a1 + a2 + a3)
}

// sdfFilter runs Iterations passes of pass over the node's SDF grid, each followed by tracking; under 1 leaves the grid as it is.
func sdfFilter(x *gn.Exec, ls *levelSet, iterations int32, pass func(l *levelSet)) error {
	if ls == nil || iterations < 1 {
		ls.set(x, false)
		return nil
	}
	if err := gn.CheckIterations(iterations); err != nil {
		return err
	}
	for range iterations {
		pass(ls)
		if err := ls.track(); err != nil {
			return err
		}
	}
	ls.set(x, true)
	return nil
}

// set sets the node's output to the filtered grid, or with changed false to the grid it was given; nil for no grid.
func (l *levelSet) set(x *gn.Exec, changed bool) {
	switch {
	case l == nil:
		setGrid(x, "Grid", gn.TFloat, nil)
	case !changed:
		setGrid(x, "Grid", gn.TFloat, l.src)
	default:
		l.g.Prune()
		setGrid(x, "Grid", gn.TFloat, l.g)
	}
}

// sdfInts reads the node's level set and its integer inputs keys.
func sdfInts(x *gn.Exec, keys ...string) (*levelSet, []int32, error) {
	ls, err := sdfInput(x)
	if err != nil {
		return nil, nil, err
	}
	out := make([]int32, len(keys))
	for i, k := range keys {
		v, err := x.Single(k, gn.TInt)
		if err != nil {
			return nil, nil, err
		}
		out[i] = v.I[0]
	}
	return ls, out, nil
}

// sdfGridOffset moves the surface Distance outwards, inwards for a negative distance, in steps of at most half a voxel, each followed by tracking; what is left under a thousandth of a step is not moved.
func sdfGridOffset(x *gn.Exec) error {
	ls, err := sdfInput(x)
	if err != nil {
		return err
	}
	d, err := x.Single("Distance", gn.TFloat)
	if err != nil {
		return err
	}
	if ls == nil {
		ls.set(x, false)
		return nil
	}
	dist := float64(d.F[0])
	cfl := ls.dx / 2
	moved := false
	if n := math.Abs(dist) / cfl; !(n <= maxVoxels) {
		return fmt.Errorf("its distance %g is %.0f half voxels, too many to move the surface by", dist, n)
	}
	for left := math.Abs(dist); left > 0.001*cfl; {
		moved = true
		delta := min(left, cfl)
		left -= delta
		delta = math.Copysign(delta, dist)
		ls.update(func(c [3]int32) float64 { return ls.get(c) - delta })
		if err := ls.track(); err != nil {
			return err
		}
	}
	ls.set(x, moved)
	return nil
}

// sdfGridMean replaces each active voxel by the mean of the Width voxels on either side of it and itself, along X, then Z, then Y, each reading the one before; a width under 1 leaves the grid as it is.
func sdfGridMean(x *gn.Exec) error {
	ls, v, err := sdfInts(x, "Width", "Iterations")
	if err != nil {
		return err
	}
	w := v[0]
	if w < 1 {
		w, v[1] = 0, 0
	}
	if err := checkFilter(w, v[1], false); err != nil {
		return err
	}
	return sdfFilter(x, ls, v[1], func(l *levelSet) {
		for _, a := range []int{0, 2, 1} {
			l.update(func(c [3]int32) float64 {
				s := 0.0
				for d := -w; d <= w; d++ {
					s += l.get(step(c, a, d))
				}
				return s / float64(2*w+1)
			})
		}
	})
}

// sdfGridMedian replaces each active voxel by the median of the cube of voxels Width on each side of it; a width under 1 leaves the grid as it is.
func sdfGridMedian(x *gn.Exec) error {
	ls, v, err := sdfInts(x, "Width", "Iterations")
	if err != nil {
		return err
	}
	w := v[0]
	if w < 1 {
		w, v[1] = 0, 0
	}
	if err := checkFilter(w, v[1], true); err != nil {
		return err
	}
	n := int64(2*w+1) * int64(2*w+1) * int64(2*w+1)
	vs := make([]float64, 0, n)
	return sdfFilter(x, ls, v[1], func(l *levelSet) {
		l.update(func(c [3]int32) float64 {
			vs = vs[:0]
			for i := -w; i <= w; i++ {
				for j := -w; j <= w; j++ {
					for k := -w; k <= w; k++ {
						vs = append(vs, l.get(offset(c, [3]int32{i, j, k})))
					}
				}
			}
			slices.Sort(vs)
			return vs[len(vs)/2]
		})
	})
}

// sdfGridLaplacian diffuses the distances: each active voxel becomes the mean of its face neighbours, a step of Δx²/6 along the Laplacian.
func sdfGridLaplacian(x *gn.Exec) error {
	ls, v, err := sdfInts(x, "Iterations")
	if err != nil {
		return err
	}
	return sdfFilter(x, ls, v[0], func(l *levelSet) {
		l.update(func(c [3]int32) float64 {
			s := 0.0
			for _, d := range faces {
				s += l.get(offset(c, d))
			}
			return s / 6
		})
	})
}

// sdfGridMeanCurvature moves the surface by its mean curvature, a step of Δx²/6 along κ|∇φ|, the sum of the principal curvatures times the gradient's length, from central differences.
func sdfGridMeanCurvature(x *gn.Exec) error {
	ls, v, err := sdfInts(x, "Iterations")
	if err != nil {
		return err
	}
	return sdfFilter(x, ls, v[0], func(l *levelSet) {
		l.update(func(c [3]int32) float64 {
			d := l.derivatives(c)
			if d.g2 == 0 {
				return d.f
			}
			return d.f + d.meanNum()/(6*d.g2)
		})
	})
}

// sdfGridFillet moves the surface outwards where it is concave, by a step of Δx²/3 along the lesser principal curvature where that is negative, so that the surface fills in its creases and leaves convex parts as they are.
func sdfGridFillet(x *gn.Exec) error {
	ls, v, err := sdfInts(x, "Iterations")
	if err != nil {
		return err
	}
	return sdfFilter(x, ls, v[0], func(l *levelSet) {
		l.update(func(c [3]int32) float64 {
			d := l.derivatives(c)
			if d.g2 == 0 {
				return d.f
			}
			g := math.Sqrt(d.g2)
			h := d.meanNum() / (2 * d.g2 * g)
			k := d.gaussNum() / (d.g2 * d.g2)
			k1 := h - math.Sqrt(max(h*h-k, 0))
			return d.f + l.dx/3*min(k1, 0)
		})
	})
}

// sdfDerivatives are the value and the first and second central differences, in index space, at a voxel.
type sdfDerivatives struct {
	f, x, y, z, xx, yy, zz, xy, xz, yz, g2 float64
}

func (l *levelSet) derivatives(c [3]int32) sdfDerivatives {
	p := func(i, j, k int32) float64 { return l.get([3]int32{c[0] + i, c[1] + j, c[2] + k}) }
	d := sdfDerivatives{f: p(0, 0, 0)}
	d.x, d.y, d.z = (p(1, 0, 0)-p(-1, 0, 0))/2, (p(0, 1, 0)-p(0, -1, 0))/2, (p(0, 0, 1)-p(0, 0, -1))/2
	d.xx, d.yy, d.zz = p(1, 0, 0)+p(-1, 0, 0)-2*d.f, p(0, 1, 0)+p(0, -1, 0)-2*d.f, p(0, 0, 1)+p(0, 0, -1)-2*d.f
	d.xy = (p(1, 1, 0) - p(1, -1, 0) - p(-1, 1, 0) + p(-1, -1, 0)) / 4
	d.xz = (p(1, 0, 1) - p(1, 0, -1) - p(-1, 0, 1) + p(-1, 0, -1)) / 4
	d.yz = (p(0, 1, 1) - p(0, 1, -1) - p(0, -1, 1) + p(0, -1, -1)) / 4
	d.g2 = d.x*d.x + d.y*d.y + d.z*d.z
	return d
}

// meanNum is the sum of the principal curvatures times the cube of the gradient's length.
func (d sdfDerivatives) meanNum() float64 {
	return d.x*d.x*(d.yy+d.zz) + d.y*d.y*(d.xx+d.zz) + d.z*d.z*(d.xx+d.yy) - 2*(d.x*d.y*d.xy+d.x*d.z*d.xz+d.y*d.z*d.yz)
}

// gaussNum is the Gaussian curvature times the gradient's length to the fourth.
func (d sdfDerivatives) gaussNum() float64 {
	return d.x*d.x*(d.yy*d.zz-d.yz*d.yz) + d.y*d.y*(d.xx*d.zz-d.xz*d.xz) + d.z*d.z*(d.xx*d.yy-d.xy*d.xy) +
		2*(d.x*d.y*(d.xz*d.yz-d.xy*d.zz)+d.y*d.z*(d.xy*d.xz-d.yz*d.xx)+d.x*d.z*(d.xy*d.yz-d.xz*d.yy))
}
