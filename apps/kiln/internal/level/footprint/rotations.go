package footprint

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/placement"
)

// parseRotations reads a rotations choice for a lattice of turns rotations: auto reports auto, all lists them all, none and 0 alone list nothing (pkg/placement's empty list allows only 0), and a comma-separated list must be strictly increasing.
func parseRotations(s string, turns int) (rots []int, auto bool, err error) {
	switch s = strings.TrimSpace(s); s {
	case RotationsAuto, "":
		return nil, true, nil
	case RotationsAll:
		for r := range turns {
			rots = append(rots, r)
		}
		return rots, false, nil
	case RotationsNone:
		return nil, false, nil
	}
	for _, part := range strings.Split(s, ",") {
		r, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || r < 0 || r >= turns {
			return nil, false, fmt.Errorf("rotations must be auto, all, none or a list of turns 0 to %d, got %q", turns-1, s)
		}
		if len(rots) > 0 && r <= rots[len(rots)-1] {
			return nil, false, fmt.Errorf("rotations must be listed once each in increasing order, got %q", s)
		}
		rots = append(rots, r)
	}
	if len(rots) == 1 && rots[0] == 0 {
		return nil, false, nil
	}
	return rots, false, nil
}

// symmetricRotations returns the rotations a shape needs: each one whose turned cells and door fronts, compared up to a shift, differ from those of every rotation before it. A shape that needs only rotation 0 gets nil, which pkg/placement reads as only 0.
func symmetricRotations(l placement.Lattice, cells, fronts []placement.Cell) []int {
	var seen []string
	var rots []int
	for r := range l.Turns() {
		key := shapeKey(l, cells, fronts, r)
		if slices.Contains(seen, key) {
			continue
		}
		seen = append(seen, key)
		rots = append(rots, r)
	}
	if len(rots) == 1 {
		return nil
	}
	return rots
}

// shapeKey describes cells and fronts turned by r and shifted so their smallest column and row are 0, so two rotations that differ only by a shift get the same key.
func shapeKey(l placement.Lattice, cells, fronts []placement.Cell, r int) string {
	turn := func(in []placement.Cell) []placement.Cell {
		out := make([]placement.Cell, len(in))
		for i, c := range in {
			out[i] = l.Rotate(c, r)
		}
		return out
	}
	tc, tf := turn(cells), turn(fronts)
	minX, minY := tc[0].X, tc[0].Y
	for _, c := range tc {
		minX, minY = min(minX, c.X), min(minY, c.Y)
	}
	shift := func(in []placement.Cell) string {
		for i := range in {
			in[i] = placement.Cell{X: in[i].X - minX, Y: in[i].Y - minY}
		}
		sortCells(in)
		var b strings.Builder
		for _, c := range in {
			fmt.Fprintf(&b, "%d,%d;", c.X, c.Y)
		}
		return b.String()
	}
	return shift(tc) + "|" + shift(tf)
}
