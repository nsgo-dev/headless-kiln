package authormeshchair

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// latdGolden holds vertex positions Blender 5.2's Lattice modifier produced, in fractions of the lattice span; testdata/gen/lattice.py writes it.
type latdGolden struct {
	Xs         []float64
	Axis       map[string][][]float64
	GridPoints [][3]float64
	GridMoves  [][2][3]float64
	Grid       map[string][][3]float64
}

func TestLatticeMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/lattice.json")
	if err != nil {
		t.Fatal(err)
	}
	var g latdGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Axis) != 4 || len(g.Grid) != 4 {
		t.Fatalf("golden holds %d axis and %d grid cases", len(g.Axis), len(g.Grid))
	}
	unit := func(res [3]int, interp string) *latticeGrid {
		return &latticeGrid{res: res, min: [3]float64{-0.5, -0.5, -0.5}, size: [3]float64{1, 1, 1}, interp: interp, deltas: make([][3]float64, res[0]*res[1]*res[2])}
	}
	// Blender stores the deformed positions as float32.
	const tol = 1e-6
	for interp, rows := range g.Axis {
		var worst float64
		for k, row := range rows {
			lg := unit([3]int{5, 1, 1}, interp)
			lg.deltas[lg.index(k, 0, 0)] = [3]float64{0, 1, 0}
			for i, x := range g.Xs {
				got := lg.offset([3]float64{x, 0, 0})[1]
				worst = max(worst, math.Abs(got-row[i]))
				if math.Abs(got-row[i]) > tol {
					t.Errorf("%s point %d at x=%g: lifted %v, Blender %v", interp, k, x, got, row[i])
				}
			}
		}
		lg := unit([3]int{4, 3, 3}, interp)
		for _, m := range g.GridMoves {
			lg.deltas[lg.index(int(m[0][0]), int(m[0][1]), int(m[0][2]))] = m[1]
		}
		for i, p := range g.GridPoints {
			d := lg.offset(p)
			for a := range 3 {
				got := p[a] + d[a]
				worst = max(worst, math.Abs(got-g.Grid[interp][i][a]))
				if math.Abs(got-g.Grid[interp][i][a]) > tol {
					t.Errorf("%s grid point %v: moved to %v, Blender %v", interp, p, got, g.Grid[interp][i])
				}
			}
		}
		t.Logf("%s: max error vs Blender %.3g", interp, worst)
	}
}
