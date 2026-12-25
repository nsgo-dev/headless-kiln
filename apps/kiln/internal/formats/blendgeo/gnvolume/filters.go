package gnvolume

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The grid filters: Prune Grid, Dilate and Erode Grid, Grid Mean and Grid Median. Written from the Blender manual and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_filter_fixtures.py, without reference to Blender's or OpenVDB's source code.

// The Mode menu of Prune Grid, and the Connectivity and Tiles menus of Dilate and Erode Grid.
const (
	pruneInactive  = 0
	pruneThreshold = 1
	pruneSDF       = 2

	connectFace   = 0
	connectEdge   = 1
	connectVertex = 2

	tilesIgnore   = 0
	tilesExpand   = 1
	tilesPreserve = 2
)

// errNegativeSDF is the error for SDF pruning of a grid whose background is negative, which Blender 5.2 stops on.
var errNegativeSDF = errors.New("SDF pruning needs a background of zero or more")

// gridPrune makes the grid smaller without changing what it reads as: Inactive drops what holds no active value, so that it reads as the background; SDF does so too, but keeps the inside of a level set, where the values are negative, at the negated background; Threshold, of the grid's type, makes each leaf of one state whose values span at most Threshold in each channel a tile of their median, and each block of tiles alike a tile of the level above.
func gridPrune(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	th, err := x.Single("Threshold", t)
	if err != nil {
		return err
	}
	if g == nil {
		setGrid(x, "Grid", t, nil)
		return nil
	}
	out := g.Copy()
	switch mode.I[0] {
	case pruneInactive:
		out.PruneInactive(false)
	case pruneSDF:
		signed := t == gn.TFloat || t == gn.TInt
		if signed && g.Background[0] < 0 {
			return errNegativeSDF
		}
		out.PruneInactive(signed)
	default:
		out.PruneTolerance(gn.GridValueOf(th, 0))
	}
	setGrid(x, "Grid", t, out)
	return nil
}

// neighbours returns the offsets of the voxels next to one across a face, and with Edge or Vertex across an edge or a corner too.
func neighbours(connect int32) [][3]int32 {
	var out [][3]int32
	for i := int32(-1); i <= 1; i++ {
		for j := int32(-1); j <= 1; j++ {
			for k := int32(-1); k <= 1; k++ {
				n := abs32(i) + abs32(j) + abs32(k)
				if n == 0 || n == 3 && connect != connectVertex || n == 2 && connect == connectFace {
					continue
				}
				out = append(out, [3]int32{i, j, k})
			}
		}
	}
	return out
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func offset(c, d [3]int32) [3]int32 { return [3]int32{c[0] + d[0], c[1] + d[1], c[2] + d[2]} }

// gridDilateErode grows the grid's active voxels by Steps voxels into their neighbours, each keeping the value it held, or shrinks them by -Steps, deactivating the voxels next to an inactive one; leaves left with no active voxel are dropped. Tiles: Ignore leaves the tiles as they are, active neighbours that neither grow nor shrink; Expand makes them voxels first; Preserve does too, but keeps as a tile each that comes out whole.
func gridDilateErode(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	connect, err := x.Single("Connectivity", gn.TMenu)
	if err != nil {
		return err
	}
	tiles, err := x.Single("Tiles", gn.TMenu)
	if err != nil {
		return err
	}
	steps, err := x.Single("Steps", gn.TInt)
	if err != nil {
		return err
	}
	n := int(steps.I[0])
	if g == nil || n == 0 {
		setGrid(x, "Grid", t, g)
		return nil
	}
	// Even a single voxel grows to an octahedron of about 4/3 n³ voxels in n steps.
	if f := float64(n); n > 0 && len(g.Active()) > 0 && 4*f*f*f/3 > maxVoxels {
		return fmt.Errorf("%d steps grow the grid to more than %d voxels", n, maxVoxels)
	}
	out := g.Copy()
	var whole []gn.GridItem
	if tiles.I[0] != tilesIgnore {
		if tiles.I[0] == tilesPreserve {
			for _, a := range g.Active() {
				if a.Extent > 1 {
					whole = append(whole, a)
				}
			}
		}
		if out, err = g.Voxelize(maxVoxels); err != nil {
			return err
		}
	}
	nb := neighbours(connect.I[0])
	for range max(n, -n) {
		active := len(out.Active())
		if active == 0 {
			break
		}
		if n < 0 {
			// Tiles do not erode, so a step can be the last without leaving nothing.
			if erode(out, nb) == 0 {
				break
			}
			continue
		}
		dilate(out, nb)
		// A step that reaches no new voxel is the last that changes the grid.
		grown := len(out.Active())
		if grown == active {
			break
		}
		if grown > maxVoxels {
			return fmt.Errorf("%d steps grow the grid to more than %d voxels", n, maxVoxels)
		}
	}
	if n < 0 {
		out.PruneInactive(false)
	}
	for _, a := range whole {
		if intact(out, a) {
			out.SetTile(a.Coord, a.Extent, a.Value, true)
		}
	}
	setGrid(x, "Grid", t, out)
	return nil
}

// dilate activates the inactive neighbours of the active voxels.
func dilate(g *gn.Grid, nb [][3]int32) {
	var grow [][3]int32
	for _, a := range g.Active() {
		if a.Extent > 1 {
			continue
		}
		for _, d := range nb {
			c := offset(a.Coord, d)
			if _, on := g.Get(c); !on {
				grow = append(grow, c)
			}
		}
	}
	for _, c := range grow {
		v, _ := g.Get(c)
		g.Set(c, v, true)
	}
}

// erode deactivates the active voxels with an inactive neighbour, keeping their values.
func erode(g *gn.Grid, nb [][3]int32) int {
	var shrink [][3]int32
	for _, a := range g.Active() {
		if a.Extent > 1 {
			continue
		}
		for _, d := range nb {
			if _, on := g.Get(offset(a.Coord, d)); !on {
				shrink = append(shrink, a.Coord)
				break
			}
		}
	}
	for _, c := range shrink {
		v, _ := g.Get(c)
		g.Set(c, v, false)
	}
	return len(shrink)
}

// intact reports whether every voxel of tile a is still active and holds its value.
func intact(g *gn.Grid, a gn.GridItem) bool {
	for i := range a.Extent {
		for j := range a.Extent {
			for k := range a.Extent {
				v, on := g.Get([3]int32{a.Coord[0] + i, a.Coord[1] + j, a.Coord[2] + k})
				if !on || v != a.Value {
					return false
				}
			}
		}
	}
	return true
}

// filter reads the Width and Iterations of Grid Mean or Grid Median and sets the output to the grid after Iterations passes of pass, each over the grid the one before made, and each voxel's from a row of voxels, or with cube set a cube; a width or iteration count under 1 leaves the grid as it is.
func filter(x *gn.Exec, cube bool, pass func(g *gn.Grid, t gn.Type, w int32) *gn.Grid) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	w, err := x.Single("Width", gn.TInt)
	if err != nil {
		return err
	}
	it, err := x.Single("Iterations", gn.TInt)
	if err != nil {
		return err
	}
	if g != nil && w.I[0] > 0 {
		if err := checkFilter(w.I[0], it.I[0], cube); err != nil {
			return err
		}
		for range it.I[0] {
			g = pass(g, t, w.I[0])
		}
	}
	setGrid(x, "Grid", t, g)
	return nil
}

// checkFilter returns an error when a filter reads more voxels for each voxel than maxVoxels, w on each side of it in a row or a cube, or runs too many iterations.
func checkFilter(w, iterations int32, cube bool) error {
	n := 2*float64(w) + 1
	if cube {
		n = n * n * n
	}
	if n > maxVoxels {
		return fmt.Errorf("its width %d reads more than %d voxels for each", w, maxVoxels)
	}
	return gn.CheckIterations(iterations)
}

// gridMean replaces each active voxel by the mean of the Width voxels on either side of it and itself, along X, then Z, then Y, each pass reading the one before; the voxels it reads that are not active keep their values, and the tiles stay. An integer grid's means are truncated.
func gridMean(x *gn.Exec) error {
	return filter(x, false, func(g *gn.Grid, t gn.Type, w int32) *gn.Grid {
		for _, axis := range []int{0, 2, 1} {
			g = meanPass(g, t, w, axis)
		}
		return g
	})
}

func meanPass(g *gn.Grid, t gn.Type, w int32, axis int) *gn.Grid {
	out := g.Copy()
	n := float64(2*w + 1)
	for _, a := range g.Active() {
		if a.Extent > 1 {
			continue
		}
		var s gn.GridValue
		for d := -w; d <= w; d++ {
			v, _ := g.Get(step(a.Coord, axis, d))
			for k := range s {
				s[k] += v[k]
			}
		}
		for k := range s {
			if t == gn.TInt {
				s[k] = float64(int64(s[k]) / int64(n))
			} else {
				s[k] = float64(float32(s[k] / n))
			}
		}
		out.Set(a.Coord, s, true)
	}
	return out
}

// gridMedian replaces each active voxel by the median of the cube of voxels Width on each side of it, vectors ordered by X, then Y, then Z; the voxels it reads that are not active keep their values, and the tiles stay.
func gridMedian(x *gn.Exec) error {
	return filter(x, true, func(g *gn.Grid, _ gn.Type, w int32) *gn.Grid {
		out := g.Copy()
		vs := make([]gn.GridValue, 0, (2*w+1)*(2*w+1)*(2*w+1))
		for _, a := range g.Active() {
			if a.Extent > 1 {
				continue
			}
			vs = vs[:0]
			for i := -w; i <= w; i++ {
				for j := -w; j <= w; j++ {
					for k := -w; k <= w; k++ {
						v, _ := g.Get(offset(a.Coord, [3]int32{i, j, k}))
						vs = append(vs, v)
					}
				}
			}
			out.Set(a.Coord, gn.MedianGridValue(vs), true)
		}
		return out
	})
}
