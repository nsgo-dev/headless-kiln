package scenewater

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
)

// block is a box from lo to hi, each of its faces in 2n*n triangles.
func block(piece int32, n int, lo, hi [3]float64) []scenehollow.Tri {
	var out []scenehollow.Tri
	for side := range 6 {
		a := side / 2
		u, v := (a+1)%3, (a+2)%3
		at := func(i, j int) (p [3]float64) {
			p[a] = lo[a]
			if side%2 == 1 {
				p[a] = hi[a]
			}
			p[u] = lo[u] + (hi[u]-lo[u])*float64(i)/float64(n)
			p[v] = lo[v] + (hi[v]-lo[v])*float64(j)/float64(n)
			return p
		}
		for i := range n {
			for j := range n {
				p, q, r, s := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
				if side%2 == 0 {
					q, s = s, q
				}
				out = append(out, scenehollow.Tri{V: [3][3]float64{p, q, r}, Piece: piece}, scenehollow.Tri{V: [3][3]float64{p, r, s}, Piece: piece})
			}
		}
	}
	return out
}

const (
	wall = iota
	ledge
	ground
)

// porch is a wall that faces +Z with a ledge across it at y = 0.7 and ground below the ledge that does not touch either.
func porch(t *testing.T, n int) *Model {
	t.Helper()
	var tris []scenehollow.Tri
	tris = append(tris, block(wall, n, [3]float64{-0.5, 0, -0.1}, [3]float64{0.5, 1, 0})...)
	tris = append(tris, block(ledge, n, [3]float64{-0.3, 0.68, -0.05}, [3]float64{0.3, 0.72, 0.2})...)
	tris = append(tris, block(ground, n, [3]float64{-0.5, -0.1, 0.05}, [3]float64{0.5, -0.05, 0.4})...)
	m, err := New(context.Background(), tris, 1.0/60, func(_ [3]float64, tri int) int32 { return tris[tri].Piece })
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func anything(int32) bool { return true }

var (
	out = [3]float64{0, 0, 1}
	up  = [3]float64{0, 1, 0}
)

// TestWaterRuns checks that water gathers below and above the ledge, runs down the wall from there and fades, and that edges and not faces stand proud.
func TestWaterRuns(t *testing.T) {
	m := porch(t, 3)
	w := m.Run(anything)
	at := func(x, y float64) Film { return w.At([3]float64{x, y, 0}, out) }
	if seam, open := at(0, 0.679).Source, at(0, 0.35).Source; seam < 0.1 || open > 0.005 {
		t.Errorf("water gathers by %.3f in the seam and by %.3f on the open wall", seam, open)
	}
	near, far, beside := at(0, 0.62).Run, at(0, 0.3).Run, at(0.42, 0.62).Run
	if near < 0.25 || far > 0.6*near || beside > 0.6*near {
		t.Errorf("below the ledge %.3f runs down, further down %.3f and beside it %.3f", near, far, beside)
	}
	edge := w.At([3]float64{0, 0.72, 0.2}, [3]float64{0, math.Sqrt2 / 2, math.Sqrt2 / 2}).Rub
	if face := at(0, 0.35).Rub; edge < 0.5 || face > 0.05 {
		t.Errorf("the edge of the ledge is rubbed by %.3f and the wall by %.3f", edge, face)
	}
	if f := (&Model{}).Run(anything).At([3]float64{}, up); f != (Film{}) {
		t.Errorf("an empty model is wet: %v", f)
	}
}

// TestWaterFrom checks that water of one material alone runs on to the others and drips on what lies below without touching it.
func TestWaterFrom(t *testing.T) {
	m := porch(t, 3)
	w := m.Run(func(mat int32) bool { return mat == ledge })
	if f := w.At([3]float64{0, 0.677, 0}, out); f.Source > 0.1 {
		t.Errorf("the wall gives %.3f of water, which only the ledge should", f.Source)
	}
	below, beside := 0.0, 0.0
	for i := range 40 {
		below = max(below, w.At([3]float64{float64(i)*0.01 - 0.2, -0.05, 0.19}, up).Run)
		beside = max(beside, w.At([3]float64{float64(i)*0.001 + 0.44, -0.05, 0.19}, up).Run)
	}
	if below < 0.004 || beside > 0.2*below {
		t.Errorf("the ledge drips %.3f on the ground below it and %.3f beside it", below, beside)
	}
	if f := m.Run(func(int32) bool { return false }).At([3]float64{0, 0.62, 0}, out); f.Run != 0 || f.Source != 0 {
		t.Errorf("water comes from nowhere: %v", f)
	}
}

// TestWaterIgnoresMesh checks that how finely the model is meshed does not move the water.
func TestWaterIgnoresMesh(t *testing.T) {
	a, b := porch(t, 1).Run(anything), porch(t, 9).Run(anything)
	for i := range 60 {
		p := [3]float64{-0.25 + float64(i%6)*0.1, 0.08 + float64(i/6)*0.06, 0}
		f, g := a.At(p, out), b.At(p, out)
		if math.Abs(f.Source-g.Source) > 0.12 || math.Abs(f.Run-g.Run) > 0.15 || math.Abs(f.Rub-g.Rub) > 0.12 {
			t.Errorf("at %.2f the coarse mesh is wet by %.3f and the fine one by %.3f", p, f, g)
		}
	}
}
