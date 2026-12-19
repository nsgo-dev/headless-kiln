// Package dem reads elevation grids for terrain: Kiln's own 16-bit RAW exports (Unreal's `.r16` and Unity's `.raw` layouts), 32-bit float RAW, SRTM `.hgt` tiles, Esri ASCII grids and single-band GeoTIFF DEMs. It needs only the standard library and golang.org/x/image's TIFF LZW decoder, and reprojects nothing: a georeferenced grid reports its cell size in its own units, and degrees are turned into approximate metres on a sphere.
package dem

import (
	"errors"
	"fmt"
	"math"
)

// MaxSamples bounds the samples of one grid (8192 x 8192), so a header cannot ask for more memory than a terrain could use.
const MaxSamples = 1 << 26

// Cell units of Grid.CellUnit.
const (
	UnitMetre  = "m"
	UnitDegree = "deg"
)

// metresPerDegree is the arc length of one degree on the IUGG mean-radius sphere (6371008.8 m).
const metresPerDegree = 2 * math.Pi * 6371008.8 / 360

// Grid is a decoded elevation grid.
type Grid struct {
	Format     string
	Cols, Rows int
	// Heights holds Cols*Rows samples row by row in the order the file stores them: row 0 is the north edge of a georeferenced grid.
	Heights []float64
	// Metric reports heights in metres; otherwise they are sample values whose full scale is Full.
	Metric bool
	Full   float64
	// CellX and CellY are the spacing between samples in CellUnit, zero when the file does not say.
	CellX, CellY float64
	CellUnit     string
	// CentreLat is the latitude of the grid's centre in degrees, when HasLat.
	CentreLat float64
	HasLat    bool
	// West and North are the longitude and latitude in degrees of the sample in row 0, column 0 of a grid in degrees, when HasCorner; with CellX and CellY they place every sample on the globe.
	West, North float64
	HasCorner   bool
	// Filled counts void or NODATA samples filled from their neighbours.
	Filled int
}

// Range returns the lowest and highest height.
func (g *Grid) Range() (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, h := range g.Heights {
		lo = math.Min(lo, h)
		hi = math.Max(hi, h)
	}
	return lo, hi
}

// CellMetres returns the sample spacing in metres. Degrees become metres on a sphere, east-west scaled by the cosine of the centre latitude, so they need HasLat.
func (g *Grid) CellMetres() (x, y float64, ok bool) {
	if g.CellX <= 0 || g.CellY <= 0 {
		return 0, 0, false
	}
	switch g.CellUnit {
	case UnitMetre:
		return g.CellX, g.CellY, true
	case UnitDegree:
		if !g.HasLat {
			return 0, 0, false
		}
		return g.CellX * metresPerDegree * math.Cos(g.CentreLat*math.Pi/180), g.CellY * metresPerDegree, true
	}
	return 0, 0, false
}

func checkDims(cols, rows, limit int) error {
	if cols <= 0 || rows <= 0 {
		return fmt.Errorf("grid size %dx%d must be positive", cols, rows)
	}
	if cols > limit || rows > limit || int64(cols)*int64(rows) > int64(limit) {
		return fmt.Errorf("grid size %dx%d exceeds %d samples", cols, rows, limit)
	}
	if cols < 2 || rows < 2 {
		return fmt.Errorf("grid size %dx%d needs at least 2 samples per side", cols, rows)
	}
	return nil
}

// fillVoids replaces the samples void marks with the mean of their valid 8-neighbours, ring by ring inward from the void's edge, so every ring reads only the rings before it and the result does not depend on scan order.
func fillVoids(heights []float64, void []bool, cols, rows int) (int, error) {
	var frontier []int
	queued := make([]bool, len(heights))
	neighbours := func(i int, visit func(j int)) {
		x, y := i%cols, i/cols
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				nx, ny := x+dx, y+dy
				if (dx != 0 || dy != 0) && nx >= 0 && nx < cols && ny >= 0 && ny < rows {
					visit(ny*cols + nx)
				}
			}
		}
	}
	voids := 0
	for i, v := range void {
		if !v {
			continue
		}
		voids++
		edge := false
		neighbours(i, func(j int) { edge = edge || !void[j] })
		if edge {
			frontier = append(frontier, i)
			queued[i] = true
		}
	}
	if voids == 0 {
		return 0, nil
	}
	if voids == len(heights) {
		return 0, errors.New("every sample is void")
	}
	values := make([]float64, 0, len(frontier))
	for len(frontier) > 0 {
		values = values[:0]
		for _, i := range frontier {
			sum, n := 0.0, 0
			neighbours(i, func(j int) {
				if !void[j] {
					sum += heights[j]
					n++
				}
			})
			values = append(values, sum/float64(n))
		}
		var next []int
		for k, i := range frontier {
			heights[i] = values[k]
			void[i] = false
		}
		for _, i := range frontier {
			neighbours(i, func(j int) {
				if void[j] && !queued[j] {
					queued[j] = true
					next = append(next, j)
				}
			})
		}
		frontier = next
	}
	return voids, nil
}
