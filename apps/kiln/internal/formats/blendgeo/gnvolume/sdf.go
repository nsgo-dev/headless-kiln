package gnvolume

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
)

// The SDF nodes: Mesh to SDF Grid, Points to SDF Grid and Points to Volume, which make grids of the distance to a surface, and SDF Grid Boolean, which combines them. Written from the Blender manual and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_sdf_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The operations of SDF Grid Boolean, as Mesh Boolean numbers them.
const (
	sdfIntersect  = 0
	sdfUnion      = 1
	sdfDifference = 2
)

// The Resolution Mode menu of Points to Volume.
const (
	pointsToVolumeAmount = 0
	pointsToVolumeSize   = 1
)

// sdfTransform is the transform of a grid of voxel size vs: index space scaled by vs.
func sdfTransform(vs float64) [16]float64 {
	return [16]float64{vs, 0, 0, 0, 0, vs, 0, 0, 0, 0, vs, 0, 0, 0, 0, 1}
}

// meshToSDFGrid is the signed distance to the mesh's surface, negative inside, at the voxels within Band Width voxels of it, at least one; the others are inactive and hold the band's width, negated inside, which is also the background. The distance is to the nearest triangle, so it is exact for a closed mesh that does not intersect itself, but in the outermost voxel of the band, where Blender's distances differ from the nearest triangle's by up to a voxel and some voxels are left out; an open mesh has no inside and only positive distances, and where closed meshes overlap Blender's distances differ near the surfaces inside the overlap. A Voxel Size of 0 makes an empty grid, and a negative one mirrors the grid's transform.
func meshToSDFGrid(x *gn.Exec) error {
	geo, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	size, err := x.Single("Voxel Size", gn.TFloat)
	if err != nil {
		return err
	}
	width, err := x.Single("Band Width", gn.TInt)
	if err != nil {
		return err
	}
	vs := float64(size.F[0])
	if vs == 0 {
		empty := gn.NewGrid(gn.TFloat, gn.GridValue{})
		empty.LevelSet = true
		setGrid(x, "SDF Grid", gn.TFloat, empty)
		return nil
	}
	band := float64(max(1, width.I[0]))
	bg := float64(float32(band * math.Abs(vs)))
	out := gn.NewGrid(gn.TFloat, gn.GridValue{bg})
	out.Transform = sdfTransform(vs)
	out.LevelSet = true
	var m *gn.Mesh
	if geo != nil {
		m = geo.Mesh
	}
	if m == nil || m.Verts() == 0 {
		setGrid(x, "SDF Grid", gn.TFloat, out)
		return nil
	}
	d, near, err := blendvol.SignedDistance(indexTriangles(m, vs), band)
	if err != nil {
		return err
	}
	n := 0
	for k := range d.Size[2] {
		for j := range d.Size[1] {
			for i := range d.Size[0] {
				c := [3]int32{int32(d.Min[0] + i), int32(d.Min[1] + j), int32(d.Min[2] + k)}
				switch v := d.Values[n]; {
				case near[n]:
					out.Set(c, gn.GridValue{float64(v * float32(math.Abs(vs)))}, true)
				case v < 0:
					out.Set(c, gn.GridValue{-bg}, false)
				}
				n++
			}
		}
	}
	out.Prune()
	setGrid(x, "SDF Grid", gn.TFloat, out)
	return nil
}

// sphere is a point of a Points to SDF Grid or Points to Volume input: its position and radius.
type sphere struct {
	p [3]float64
	r float64
}

// spheres returns the points of geo's meshes, point clouds and curves, each with its Radius; points inside instances are left out.
func spheres(x *gn.Exec, geo *gn.Geometry) ([]sphere, error) {
	if geo == nil {
		return nil, nil
	}
	radius, err := x.Field("Radius", gn.TFloat)
	if err != nil {
		return nil, err
	}
	var comps []gn.Component
	if geo.Mesh != nil {
		comps = append(comps, geo.Mesh)
	}
	if geo.Points != nil {
		comps = append(comps, geo.Points)
	}
	if geo.Curves != nil {
		comps = append(comps, geo.Curves)
	}
	var out []sphere
	for _, comp := range comps {
		pos := comp.Attrs().Get("position")
		if pos == nil {
			continue
		}
		r, err := gn.NewContext(comp, gn.Point).Eval(radius)
		if err != nil {
			return nil, err
		}
		for i := range comp.Size(gn.Point) {
			v := pos.Data.Vec(i)
			out = append(out, sphere{[3]float64{float64(v.X), float64(v.Y), float64(v.Z)}, float64(r.Float(i))})
		}
	}
	return out, nil
}

// sphereDistance returns the least distance from a voxel centre to the surfaces of the spheres, minus their radius, in voxels of size vs, at each voxel within reach of a sphere: reach voxels beyond its surface, and all of its inside. Voxels where the distance is reach or more are left out.
func sphereDistance(ss []sphere, vs, reach float64) (map[[3]int32]float64, error) {
	n := 0
	for _, s := range ss {
		e := int(math.Ceil(max(s.r/vs+reach, 0)))*2 + 1
		if n += e * e * e; n > maxVoxels {
			return nil, fmt.Errorf("the spheres cover more than %d voxels", maxVoxels)
		}
	}
	d := map[[3]int32]float64{}
	for _, s := range ss {
		c := [3]float64{s.p[0] / vs, s.p[1] / vs, s.p[2] / vs}
		r := s.r / vs
		e := r + reach
		if e <= 0 {
			continue
		}
		var lo, hi [3]int32
		for a := range 3 {
			lo[a], hi[a] = int32(math.Floor(c[a]-e)), int32(math.Ceil(c[a]+e))
		}
		for i := lo[0]; i <= hi[0]; i++ {
			for j := lo[1]; j <= hi[1]; j++ {
				for k := lo[2]; k <= hi[2]; k++ {
					dx, dy, dz := float64(i)-c[0], float64(j)-c[1], float64(k)-c[2]
					v := math.Sqrt(dx*dx+dy*dy+dz*dz) - r
					if v >= reach {
						continue
					}
					key := [3]int32{i, j, k}
					if old, ok := d[key]; !ok || v < old {
						d[key] = v
					}
				}
			}
		}
	}
	return d, nil
}

// pointsToSDFGrid is the union of a sphere of Radius around each point, as a distance in voxels rather than in the grid's space: a voxel within one voxel of the surface is active and holds the distance to the nearest sphere's surface over the voxel size, negative inside; the others are inactive and hold -1 inside and 1, the background, outside. A Voxel Size of 0 or less makes no grid.
func pointsToSDFGrid(x *gn.Exec) error {
	geo, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	size, err := x.Single("Voxel Size", gn.TFloat)
	if err != nil {
		return err
	}
	vs := float64(size.F[0])
	ss, err := spheres(x, geo)
	if err != nil {
		return err
	}
	if !(vs > 0) || len(ss) == 0 {
		x.Set("SDF Grid", gn.Value{Type: gn.TFloat})
		return nil
	}
	d, err := sphereDistance(ss, vs, 1)
	if err != nil {
		return err
	}
	out := gn.NewGrid(gn.TFloat, gn.GridValue{1})
	out.Transform = sdfTransform(vs)
	out.LevelSet = true
	for c, v := range d {
		if v > -1 {
			out.Set(c, gn.GridValue{float64(float32(v))}, true)
		} else {
			out.Set(c, gn.GridValue{-1}, false)
		}
	}
	out.Prune()
	setGrid(x, "SDF Grid", gn.TFloat, out)
	return nil
}

// pointsToVolume is a volume of one grid, density: Density times the depth of each voxel inside the union of a sphere of Radius around each point, in voxels, up to one voxel deep, and the voxels inside active. The voxel size is Voxel Size, or the diagonal of the points' bounds plus twice the largest radius over Voxel Amount.
func pointsToVolume(x *gn.Exec) error {
	geo, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	vals := map[string]*gn.Array{}
	for _, k := range []string{"Density", "Voxel Size", "Voxel Amount"} {
		if vals[k], err = x.Single(k, gn.TFloat); err != nil {
			return err
		}
	}
	mode, err := x.Single("Resolution Mode", gn.TMenu)
	if err != nil {
		return err
	}
	ss, err := spheres(x, geo)
	if err != nil {
		return err
	}
	var vs float64
	switch mode.I[0] {
	case pointsToVolumeAmount:
		if n := float64(vals["Voxel Amount"].F[0]); n > 0 && len(ss) > 0 {
			vs = (sphereBounds(ss) + 2*maxRadius(ss)) / n
		}
	case pointsToVolumeSize:
		vs = float64(vals["Voxel Size"].F[0])
	default:
		return fmt.Errorf("resolution mode %d is not evaluated", mode.I[0])
	}
	out := gn.NewGrid(gn.TFloat, gn.GridValue{})
	if vs > 0 && len(ss) > 0 {
		out.Transform = sdfTransform(vs)
		d, err := sphereDistance(ss, vs, 0)
		if err != nil {
			return err
		}
		density := vals["Density"].F[0]
		for c, v := range d {
			out.Set(c, gn.GridValue{float64(density * float32(min(-v, 1)))}, true)
		}
	}
	x.Set("Volume", gn.GeometryValue(&gn.Geometry{Volume: &gn.Volume{Grids: []gn.NamedGrid{{Name: "density", Grid: out}}}}))
	return nil
}

// sphereBounds is the diagonal of the box around the spheres' centres.
func sphereBounds(ss []sphere) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range ss {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], s.p[a]), max(hi[a], s.p[a])
		}
	}
	d := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

func maxRadius(ss []sphere) float64 {
	r := math.Inf(-1)
	for _, s := range ss {
		r = max(r, s.r)
	}
	return r
}

// errSDFGridsDiffer is SDF Grid Boolean's error for grids of different transforms or backgrounds, which Blender resamples and kiln does not.
var errSDFGridsDiffer = errors.New("SDF Grid Boolean of grids of different transforms or backgrounds is not evaluated")

// sdfGridBoolean combines SDF grids voxel by voxel: in Difference, Grid 1 less each grid of Grid 2, the greater of its distance and the other's negated; in Union and Intersect, the grids of Grid 2, the least or the greatest of their distances. A voxel is active where the result is nearer the surface than the background. The grids must share their transform and background.
func sdfGridBoolean(x *gn.Exec) error {
	op := x.Prop("custom1")
	var gs []*gn.Grid
	if op == sdfDifference {
		g, err := grid(x, "Grid 1")
		if err != nil {
			return err
		}
		if g == nil {
			x.Set("Grid", gn.Value{Type: gn.TFloat})
			return nil
		}
		gs = append(gs, g)
	}
	ins, err := x.Ins("Grid 2")
	if err != nil {
		return err
	}
	for _, v := range ins {
		if v.Grid != nil {
			gs = append(gs, v.Grid)
		}
	}
	var f func(a, b float64) float64
	switch op {
	case sdfIntersect:
		f = math.Max
	case sdfUnion:
		f = math.Min
	case sdfDifference:
		f = func(a, b float64) float64 { return math.Max(a, -b) }
	default:
		return fmt.Errorf("SDF Grid Boolean operation %d is not evaluated", op)
	}
	if len(gs) == 0 {
		x.Set("Grid", gn.Value{Type: gn.TFloat})
		return nil
	}
	first := gs[0]
	for _, g := range gs[1:] {
		if g.Transform != first.Transform || g.Background != first.Background {
			return errSDFGridsDiffer
		}
	}
	// Every leaf any grid holds, and the leaves of its tiles.
	leaves := map[[3]int32]bool{}
	for _, g := range gs {
		g.Each(func(c [3]int32, _ *gn.GridValue, _ bool) {
			leaves[[3]int32{c[0] &^ 7, c[1] &^ 7, c[2] &^ 7}] = true
		}, func(o [3]int32, e int32, _ *gn.GridValue, _ bool) {
			for i := o[0]; i < o[0]+e; i += 8 {
				for j := o[1]; j < o[1]+e; j += 8 {
					for k := o[2]; k < o[2]+e; k += 8 {
						leaves[[3]int32{i, j, k}] = true
					}
				}
			}
		})
	}
	if len(leaves)*512 > maxVoxels {
		return fmt.Errorf("the grids cover more than %d voxels", maxVoxels)
	}
	bg := first.Background[0]
	out := gn.NewGrid(gn.TFloat, first.Background)
	out.Transform = first.Transform
	out.LevelSet = true
	for o := range leaves {
		for n := range 512 {
			c := [3]int32{o[0] + int32(n>>6), o[1] + int32(n>>3&7), o[2] + int32(n&7)}
			v, _ := first.Get(c)
			r := v[0]
			for _, g := range gs[1:] {
				w, _ := g.Get(c)
				r = f(r, w[0])
			}
			if math.Abs(r) < bg {
				out.Set(c, gn.GridValue{r}, true)
			} else if r != bg {
				out.Set(c, gn.GridValue{r}, false)
			}
		}
	}
	out.Prune()
	setGrid(x, "Grid", gn.TFloat, out)
	return nil
}
