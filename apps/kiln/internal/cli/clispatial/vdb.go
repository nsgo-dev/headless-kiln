package clispatial

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/vdb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// smokeVDBFile is the name of each volume's .vdb file, which holds every channel.
const smokeVDBFile = "volume_%04d.vdb"

const (
	// vdbLeast is the share of a channel's peak below which a cell has none of it, so that the thin haze a solver leaves all over its domain is not stored.
	vdbLeast = 1e-4
	// vdbBand is how many cells on each side of a liquid's surface know how far it is, as in the level sets other programs make.
	vdbBand = 3
)

// zUp turns a grid of Kiln's, Y up, into Blender's frame, Z up, which programs take a .vdb file to be in: kiln's x, -z and y are its x, y and z. It returns the grid's cells in the new order, each as the number it had, and its size.
func zUp(dims [3]int) ([]int, [3]int) {
	to := [3]int{dims[0], dims[2], dims[1]}
	from := make([]int, 0, dims[0]*dims[1]*dims[2])
	for z := range to[2] {
		for y := range to[1] {
			for x := range to[0] {
				from = append(from, x+dims[0]*(z+dims[1]*(dims[2]-1-y)))
			}
		}
	}
	return from, to
}

// smokePeaks is the largest density, temperature, flame and no velocity of volumes.
func smokePeaks(volumes []*smokesim.Volume) [3]float32 {
	var peaks [3]float32
	for _, v := range volumes {
		for c, vals := range [3][]float32{v.Density, v.Temperature, v.Flame} {
			for _, x := range vals {
				peaks[c] = max(peaks[c], x)
			}
		}
	}
	return peaks
}

// encodeSmokeVDB returns v, whose cells of the given size start at the corner lo, as one .vdb file with the grids density, temperature, flame and velocity, as far as v has them. peaks is smokePeaks of every frame, so that what counts as smoke does not change between them.
func encodeSmokeVDB(v *smokesim.Volume, peaks [3]float32, lo, cell [3]float64) ([]byte, error) {
	from, dims := zUp(v.Dims)
	size := [3]float64{cell[0], cell[2], cell[1]}
	origin := [3]float64{lo[0] + cell[0]/2, -(lo[2] + (float64(v.Dims[2])-0.5)*cell[2]), lo[1] + cell[1]/2}
	gas := make([]bool, len(from))
	var grids []*vdb.Grid
	for c, vals := range [3][]float32{v.Density, v.Temperature, v.Flame} {
		if vals == nil {
			continue
		}
		out := make([]float32, len(from))
		least := peaks[c] * vdbLeast
		for i, f := range from {
			if x := vals[f]; x > least {
				out[i], gas[i] = x, true
			}
		}
		grids = append(grids, &vdb.Grid{
			Name: [3]string{"density", "temperature", "flame"}[c], Class: vdb.Fog, Dims: dims, Cell: size, Origin: origin, Components: 1, Values: out,
			Active: func(i int) bool { return out[i] > 0 },
		})
	}
	if v.Velocity != nil {
		out := make([]float32, 3*len(from))
		for i, f := range from {
			if gas[i] {
				u := v.Velocity[f]
				out[3*i], out[3*i+1], out[3*i+2] = u[0], -u[2], u[1]
			}
		}
		grids = append(grids, &vdb.Grid{Name: "velocity", Class: vdb.None, Dims: dims, Cell: size, Origin: origin, Components: 3, Values: out, Active: func(i int) bool { return gas[i] }})
	}
	return vdb.Encode(grids)
}

// EncodeLiquidVDB returns the surface of a liquid as a .vdb file with one level set, surface, closed where the liquid meets the walls of its domain.
func EncodeLiquidVDB(l sceneboids.LiquidLevel) ([]byte, error) {
	// The level set needs its band outside the walls too.
	var dims [3]int
	for c, n := range l.Dims {
		dims[c] = n + 2*vdbBand
	}
	from, to := zUp(dims)
	far := vdbBand * l.Cell
	out := make([]float32, len(from))
	for i, f := range from {
		at := [3]int{f % dims[0], f / dims[0] % dims[1], f / dims[0] / dims[1]}
		wall, cell, step := math.Inf(-1), 0, 1
		for c, n := range l.Dims {
			p := at[c] - vdbBand
			wall = max(wall, float64(-p), float64(p-(n-1)))
			cell += min(max(p, 0), n-1) * step
			step *= n
		}
		out[i] = float32(min(max(float64(l.Distance[cell]), wall*l.Cell, -far), far))
	}
	// The solver knows the distance only close to the surface, and hardly inside.
	vdb.Distances(out, to, l.Cell, far)
	edge := far - 1e-3*l.Cell
	return vdb.Encode([]*vdb.Grid{{
		Name: "surface", Class: vdb.LevelSet, Dims: to, Cell: [3]float64{l.Cell, l.Cell, l.Cell},
		Origin:     [3]float64{l.Min[0] - far, -(l.Min[2] + float64(l.Dims[2]-1+vdbBand)*l.Cell), l.Min[1] - far},
		Components: 1, Values: out, Background: float32(far),
		Active: func(i int) bool { return math.Abs(float64(out[i])) < edge },
	}})
}
