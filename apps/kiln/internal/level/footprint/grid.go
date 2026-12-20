package footprint

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/placement"
)

// Hex orientations: pointy-top hexagons have rows of cells along X (a tilemap's StaggerY), flat-top ones columns along Z (StaggerX).
const (
	HexPointy = "pointy"
	HexFlat   = "flat"
)

// Grid lays placement cells over the ground plane: X is placement's column (q on the hex lattice) and Z its row (r), so seen from above with +X to the right and +Z toward the viewer a footprint turns clockwise as pkg/placement turns it, as package gridmapterrain lays them.
type Grid struct {
	// Lattice is square or hex.
	Lattice placement.Lattice
	// Hex is pointy or flat on the hex lattice.
	Hex string
	// Cell is the distance between the centres of neighbouring cells: a square's side, or a hexagon's width across its flats.
	Cell float64
	// X0 and Z0 are where the centre of cell (0, 0) lies.
	X0, Z0 float64
}

// CellAt returns the cell holding the ground point (x, z).
func (g Grid) CellAt(x, z float64) placement.Cell {
	x, z = (x-g.X0)/g.Cell, (z-g.Z0)/g.Cell
	if g.Lattice != placement.Hex {
		return placement.Cell{X: int(math.Floor(x + 0.5)), Y: int(math.Floor(z + 0.5))}
	}
	// In units of the circumradius s = Cell/√3, as x and z are already divided by Cell = s√3.
	if g.Hex == HexFlat {
		return cubeRound(2.0/3*x*math.Sqrt(3), (-x/3+z/math.Sqrt(3))*math.Sqrt(3))
	}
	return cubeRound((x/math.Sqrt(3)-z/3)*math.Sqrt(3), 2.0/3*z*math.Sqrt(3))
}

// Center returns the ground point at the centre of c.
func (g Grid) Center(c placement.Cell) (x, z float64) {
	q, r := float64(c.X), float64(c.Y)
	if g.Lattice != placement.Hex {
		return g.X0 + q*g.Cell, g.Z0 + r*g.Cell
	}
	s := g.Cell / math.Sqrt(3)
	if g.Hex == HexFlat {
		return g.X0 + 1.5*s*q, g.Z0 + g.Cell*(r+q/2)
	}
	return g.X0 + g.Cell*(q+r/2), g.Z0 + 1.5*s*r
}

// Area is the area of one cell.
func (g Grid) Area() float64 {
	if g.Lattice == placement.Hex {
		return math.Sqrt(3) / 2 * g.Cell * g.Cell
	}
	return g.Cell * g.Cell
}

// Corners returns the corners of c in order around it, for drawing its outline.
func (g Grid) Corners(c placement.Cell) [][2]float64 {
	cx, cz := g.Center(c)
	if g.Lattice != placement.Hex {
		h := g.Cell / 2
		return [][2]float64{{cx - h, cz - h}, {cx + h, cz - h}, {cx + h, cz + h}, {cx - h, cz + h}}
	}
	s := g.Cell / math.Sqrt(3)
	start := 30.0
	if g.Hex == HexFlat {
		start = 0
	}
	out := make([][2]float64, 6)
	for i := range out {
		a := (start + 60*float64(i)) * math.Pi / 180
		out[i] = [2]float64{cx + s*math.Cos(a), cz + s*math.Sin(a)}
	}
	return out
}

// cubeRound rounds fractional axial coordinates to the hexagon holding them.
func cubeRound(qf, rf float64) placement.Cell {
	sf := -qf - rf
	q, r, s := math.Round(qf), math.Round(rf), math.Round(sf)
	dq, dr, ds := math.Abs(q-qf), math.Abs(r-rf), math.Abs(s-sf)
	switch {
	case dq > dr && dq > ds:
		q = -r - s
	case dr > ds:
		r = -q - s
	}
	return placement.Cell{X: int(q), Y: int(r)}
}
