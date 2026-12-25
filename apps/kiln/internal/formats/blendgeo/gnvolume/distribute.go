package gnvolume

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Distribute Points in Grid. Written from the Blender manual and the points Blender 5.2 evaluates for testdata/gen/volume/make_volume_distribute_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The modes of Distribute Points in Grid.
const (
	distributeRandom = 0
	distributeGrid   = 1
)

// distributePointsInGrid places points in a float grid's active voxels and tiles.
//
// In Random mode each voxel or tile, in the order of the grid's tree, holds Density times its value, clamped at 0, times its volume points on average: as many as the whole part, then one more when a random number falls under the fraction, each spread uniformly over the voxel or tile. The random numbers are Mersenne Twister doubles from Seed, three per point and one for the fraction.
//
// In Grid mode the points lie on a lattice through the centre of voxel (0, 0, 0), Spacing apart along each of the grid's axes in its space, each point kept when the voxel nearest it is active and holds more than Threshold; they are listed voxel by voxel and tile by tile in the order of the grid's tree, and in each by X, then Y, then Z. A Spacing of 0 along an axis makes no points.
func distributePointsInGrid(x *gn.Exec) error {
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	in, err := scatterInputs(x, x.Prop("custom1"))
	if err != nil {
		return err
	}
	var pos []gn.Vec3
	if g != nil {
		if pos, err = in.scatter(g); err != nil {
			return err
		}
	}
	pc := &gn.PointCloud{}
	a := gn.NewArray(gn.TVector, len(pos))
	for i, p := range pos {
		a.SetVec(i, p)
	}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: a})
	x.Set("Points", gn.GeometryValue(&gn.Geometry{Points: pc}))
	return nil
}

// scatterSettings are the inputs of Distribute Points in Grid and in Volume that the mode reads.
type scatterSettings struct {
	mode      int64
	density   float64
	seed      int32
	spacing   gn.Vec3
	threshold float64
}

// scatterInputs reads the inputs mode uses.
func scatterInputs(x *gn.Exec, mode int64) (scatterSettings, error) {
	in := scatterSettings{mode: mode}
	switch mode {
	case distributeRandom:
		density, err := x.Single("Density", gn.TFloat)
		if err != nil {
			return in, err
		}
		seed, err := x.Single("Seed", gn.TInt)
		if err != nil {
			return in, err
		}
		in.density, in.seed = float64(density.F[0]), seed.I[0]
	case distributeGrid:
		spacing, err := x.Single("Spacing", gn.TVector)
		if err != nil {
			return in, err
		}
		threshold, err := x.Single("Threshold", gn.TFloat)
		if err != nil {
			return in, err
		}
		in.spacing, in.threshold = spacing.Vec(0), float64(threshold.F[0])
	default:
		return in, fmt.Errorf("Distribute Points mode %d is not evaluated", mode)
	}
	return in, nil
}

// scatter returns the points the settings place in float grid g.
func (in scatterSettings) scatter(g *gn.Grid) ([]gn.Vec3, error) {
	if in.mode == distributeRandom {
		return gridRandom(g, in.density, in.seed)
	}
	var step [3]float64
	for a, s := range [3]float32{in.spacing.X, in.spacing.Y, in.spacing.Z} {
		col := math.Sqrt(g.Transform[4*a]*g.Transform[4*a] + g.Transform[4*a+1]*g.Transform[4*a+1] + g.Transform[4*a+2]*g.Transform[4*a+2])
		step[a] = math.Abs(float64(s)) / col
		if !(step[a] > 0) || math.IsInf(step[a], 0) {
			return nil, nil
		}
	}
	return gridLattice(g, step, in.threshold)
}

// distributePointsInVolume scatters points in each float grid of the volume, in the volume's order and each from the same Seed, as Distribute Points in Grid does by the same Mode, and gives every point a radius of 0.05; grids of other types hold no points.
func distributePointsInVolume(x *gn.Exec) error {
	geo, err := x.Geometry("Volume")
	if err != nil {
		return err
	}
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	in, err := scatterInputs(x, int64(mode.I[0]))
	if err != nil {
		return err
	}
	var pos []gn.Vec3
	if geo.Volume != nil {
		for _, ng := range geo.Volume.Grids {
			if ng.Grid == nil || ng.Grid.Type != gn.TFloat {
				continue
			}
			p, err := in.scatter(ng.Grid)
			if err != nil {
				return err
			}
			if len(pos)+len(p) > maxVoxels {
				return fmt.Errorf("the volume's grids make more than %d points", maxVoxels)
			}
			pos = append(pos, p...)
		}
	}
	a := gn.NewArray(gn.TVector, len(pos))
	r := gn.NewArray(gn.TFloat, len(pos))
	for i, p := range pos {
		a.SetVec(i, p)
		r.F[i] = 0.05
	}
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: a})
	pc.Set(&gn.Attribute{Name: "radius", Domain: gn.Point, DataType: gn.DFloat, Data: r})
	x.Set("Points", gn.GeometryValue(&gn.Geometry{Points: pc}))
	return nil
}

// gridLattice returns the points of the lattice of step in index space, through index 0, whose nearest voxel is active in g with a value over threshold.
func gridLattice(g *gn.Grid, step [3]float64, threshold float64) ([]gn.Vec3, error) {
	var out []gn.Vec3
	for _, it := range treeOrdered(g) {
		if it.Value[0] <= threshold {
			continue
		}
		var n [3][]float64
		count := 1
		for a := range 3 {
			lo, hi := float64(it.Coord[a])-0.5, float64(it.Coord[a]+it.Extent)-0.5
			first := math.Ceil(lo/step[a]) - 1
			if lines := (hi - lo) / step[a]; !(lines <= maxVoxels) || math.Abs(first) > 1<<52 {
				return nil, fmt.Errorf("the lattice's spacing is too fine: %g voxels", step[a])
			}
			for k := first; k*step[a] < hi+step[a]; k++ {
				q := k * step[a]
				if c := math.Floor(q + 0.5); c >= float64(it.Coord[a]) && c < float64(it.Coord[a]+it.Extent) {
					n[a] = append(n[a], q)
				}
			}
			count *= len(n[a])
		}
		if len(out)+count > maxVoxels {
			return nil, fmt.Errorf("the lattice holds more than %d points", maxVoxels)
		}
		for _, qx := range n[0] {
			for _, qy := range n[1] {
				for _, qz := range n[2] {
					p := g.IndexToObject([3]float64{qx, qy, qz})
					out = append(out, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				}
			}
		}
	}
	return out, nil
}

// treeOrdered returns g's active voxels and tiles in the order of its tree, tiles among the voxels where they lie.
func treeOrdered(g *gn.Grid) []gn.GridItem {
	items := g.Active()
	slices.SortStableFunc(items, func(a, b gn.GridItem) int { return gn.TreeOrder(a.Coord, b.Coord) })
	return items
}

// gridRandom returns the points Random mode scatters in g's active voxels and tiles.
func gridRandom(g *gn.Grid, density float64, seed int32) ([]gn.Vec3, error) {
	det, _ := gn.AffineDeterminant(g.Transform)
	volume := math.Abs(det)
	r := newMT19937(uint32(seed))
	var out []gn.Vec3
	point := func(it gn.GridItem) {
		var q [3]float64
		for a := range 3 {
			q[a] = float64(it.Coord[a]) + r.canonical()*float64(it.Extent) - 0.5
		}
		p := g.IndexToObject(q)
		out = append(out, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	}
	for _, it := range treeOrdered(g) {
		e := float64(it.Extent)
		n := max(density*float64(it.Value[0])*volume*e*e*e, 0)
		whole := math.Floor(n)
		if math.IsNaN(n) || float64(len(out))+whole+1 > maxVoxels {
			return nil, fmt.Errorf("the grid's density makes more than %d points", maxVoxels)
		}
		for range int(whole) {
			point(it)
		}
		if r.canonical() < n-whole {
			point(it)
		}
	}
	return out, nil
}

// mt19937 is the 32-bit Mersenne Twister of Matsumoto and Nishimura (1998), the generator Random mode draws from.
type mt19937 struct {
	s [624]uint32
	i int
}

func newMT19937(seed uint32) *mt19937 {
	m := &mt19937{i: 624}
	m.s[0] = seed
	for i := 1; i < 624; i++ {
		m.s[i] = 1812433253*(m.s[i-1]^m.s[i-1]>>30) + uint32(i)
	}
	return m
}

func (m *mt19937) next() uint32 {
	if m.i >= 624 {
		for k := range 624 {
			y := m.s[k]&0x80000000 | m.s[(k+1)%624]&0x7fffffff
			v := m.s[(k+397)%624] ^ y>>1
			if y&1 != 0 {
				v ^= 0x9908b0df
			}
			m.s[k] = v
		}
		m.i = 0
	}
	y := m.s[m.i]
	m.i++
	y ^= y >> 11
	y ^= y << 7 & 0x9d2c5680
	y ^= y << 15 & 0xefc60000
	return y ^ y>>18
}

// canonical is a double in [0, 1) made of two draws, the first the low 32 bits, as C++'s generate_canonical makes one, kept under 1 when it rounds up to it.
func (m *mt19937) canonical() float64 {
	lo := float64(m.next())
	return min((lo+float64(m.next())*0x1p32)/0x1p64, 1-0x1p-53)
}
